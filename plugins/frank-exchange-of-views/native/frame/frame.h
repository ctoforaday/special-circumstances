// frame.h — the native helpers' side of the frame protocol. The Go side is
// tools/internal/nativehelper/frame.go; the two speak the same bytes, and a change to one is a
// change to both and to kVersion.
//
// Header, 16 bytes, little-endian: magic "FVNH", uint16 version, uint16 op, uint32 request id,
// uint32 payload length. Payload: fields, each a uint32 little-endian length then its bytes,
// filling the payload exactly.
//
// A response's payload is field 0, one status byte; field 1, the stderr captured during the
// request, its last kStderrKeep bytes after a line naming how many were dropped; fields 2 on, the
// op's result. The handshake's result is the helper's source digest, alone.
//
// The helper writes frames on a private descriptor that only this codec writes: claim() moves
// fd 1 there and points fd 1 at fd 2 before any library is initialised, so a library's stdout
// write lands in stderr — and, during a request, in that request's capture — never in a frame. A
// shared helper's frames cross the connection of the command it is serving instead, and between
// requests fd 1 and fd 2 are the null device.
//
// A helper is one of two kinds, and which is decided by its starter (nativehelper's client.go and
// shared.go). A PRIVATE CHILD answers one command over stdin and stdout and ends on stdin EOF. A
// SHARED HELPER is started with NATIVE_HELPER_SERVE set, answers every command that connects to the
// listening socket it was handed, one connection at a time, and ends itself (share).
#ifndef FEOV_NATIVE_FRAME_H
#define FEOV_NATIVE_FRAME_H

#include <cstddef>
#include <cstdint>
#include <functional>
#include <string>
#include <vector>

namespace feov {
namespace frame {

constexpr uint32_t kMagic = 0x484E5646u;  // "FVNH" as little-endian bytes
constexpr uint16_t kVersion = 2;
constexpr size_t kHeaderSize = 16;
constexpr uint32_t kMaxPayload = 64u << 20;
constexpr size_t kMaxFields = 1u << 16;
// kStderrKeep bounds a request's captured stderr. nativehelper.StderrKeep is the same number.
constexpr size_t kStderrKeep = 64u << 10;

// Ops 0-15 are the protocol's own and every helper answers them; a helper's own ops start at
// kFirstHelperOp.
enum Op : uint16_t {
  kHandshake = 0,
  kSelftestStdout = 1,
  kSelftestSleep = 2,
  kFirstHelperOp = 16,
};

enum Status : uint8_t {
  kOK = 0,
  kOpError = 1,    // the op refused; the result's first field is its message
  kUnknownOp = 2,  // no such op
};

struct Frame {
  uint16_t version = kVersion;
  uint16_t op = 0;
  uint32_t id = 0;
  std::vector<std::string> fields;
};

struct Header {
  uint16_t version;
  uint16_t op;
  uint32_t id;
  uint32_t length;
};

// decode_header reads a header from exactly kHeaderSize bytes. On a bad magic or an oversized
// length it returns false and sets *err.
bool decode_header(const uint8_t* p, Header* h, std::string* err);

// decode_fields splits a payload into fields, which must fill it exactly.
bool decode_fields(const uint8_t* p, size_t n, std::vector<std::string>* fields, std::string* err);

// decode decodes one whole frame from exactly n bytes.
bool decode(const uint8_t* p, size_t n, Frame* f, std::string* err);

// encode renders a frame; false when it exceeds the bounds the decoder enforces.
bool encode(const Frame& f, std::string* out, std::string* err);

// claim takes the frame descriptor: it duplicates fd 1 for frames, points fd 1 at fd 2, and on
// Windows sets binary mode on stdin and the frame descriptor. Call it first in main, before any
// library is initialised. False with *err set when a descriptor call fails.
bool claim(std::string* err);

// share makes this process a shared helper when NATIVE_HELPER_SERVE is set; unset, it returns true
// and the helper is a private child. Call it right after claim, before the helper reads or opens
// anything. The variable is three lines: "<idle ms> <turn ms> <cores> <digest>", the executable's
// path, and the lock file's path. Descriptor 3 is the listening socket and descriptor 4 the lock
// file, locked: this process holds both until it dies, and holds no other descriptor above 2 it
// was started with. False with *err set when the variable is malformed, and on Windows whenever it
// is set. It exits the process when descriptor 4 is not the file at the lock's path: the name was
// given to another helper.
//
// From here on a timer ends the process when a load or a turn runs past <turn ms>, when it has
// answered no op for <idle ms> and is in no turn, and when the lock file is no longer the one it
// holds. The bounds count only the time the process was running.
bool share(std::string* err);

// cores is how many CPU cores a request may use: the number share was given, 1 for a private child.
int cores();

// read_frame reads one request from stdin, or from a shared helper's connection. It returns 1 for a
// frame, 0 for a clean EOF before a frame begins, -1 for an error (*err set).
int read_frame(Frame* f, std::string* err);

// write_frame writes one frame whole on the frame descriptor, or on a shared helper's connection.
bool write_frame(const Frame& f, std::string* err);

// Capture points fd 1 and fd 2 together at the capture file for one request, and restores both to
// where fd 2 pointed: stderr, or the null device in a shared helper. The capture file is the
// descriptor given to use, else NATIVE_HELPER_CAPTURE when set, else a temporary file deleted when
// the helper exits.
class Capture {
 public:
  Capture() = default;
  Capture(const Capture&) = delete;
  Capture& operator=(const Capture&) = delete;
  ~Capture();
  // use takes the open descriptor fd as the capture file, and closes it with this object.
  void use(int fd) { file_ = fd; }
  bool begin(std::string* err);
  // end restores the descriptors and returns the last kStderrKeep bytes written during the
  // request; when more was written, they follow the line "frame: <n> earlier bytes of stderr
  // dropped".
  std::string end();

 private:
  int saved_err_ = -1;
  int file_ = -1;
};

// A handler answers one of the helper's own ops: it sets *result and returns kOK, or sets
// result to one message and returns kOpError. It returns kUnknownOp for an op it lacks.
using Handler = std::function<Status(uint16_t op, const std::vector<std::string>& args,
                                     std::vector<std::string>* result)>;

// serve is a helper's main loop: claim, then answer the handshake (the digest), the self-test ops
// and the handler's ops, each under a Capture.
//
// For a private child it runs until stdin ends and returns the process exit status: 0 on EOF,
// non-zero on a protocol or descriptor error. With NATIVE_HELPER_SELFTEST_STDOUT=1 in its
// environment it also writes to stdout, as selftest-stdout does, before the first request and after
// each response, where no capture covers the write.
//
// For a shared helper it writes the line "ready" to stderr, the last one its starter reads, and never
// returns. It takes one connection at a time from the listening socket: the handshake, with the
// command's capture file as a descriptor beside it; its answer, which begins the command's turn; one
// request and its response. A connection that breaks a step is closed and costs only itself.
int serve(const std::string& digest, const Handler& handler);

}  // namespace frame
}  // namespace feov

#endif

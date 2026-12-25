// frame.cpp — the frame codec, the frame descriptor, the per-request capture and the main loop
// every native helper runs. See frame.h for the wire format.
#include "frame.h"

#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <sstream>

#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#include <windows.h>
#else
#include <dirent.h>
#include <fcntl.h>
#include <sys/resource.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <sys/uio.h>
#include <time.h>
#include <unistd.h>

#include <algorithm>
#include <atomic>
#include <chrono>
#include <csignal>
#include <system_error>
#include <thread>
#endif

namespace feov {
namespace frame {

namespace {

uint16_t get16(const uint8_t* p) { return static_cast<uint16_t>(p[0] | (p[1] << 8)); }

uint32_t get32(const uint8_t* p) {
  return static_cast<uint32_t>(p[0]) | (static_cast<uint32_t>(p[1]) << 8) |
         (static_cast<uint32_t>(p[2]) << 16) | (static_cast<uint32_t>(p[3]) << 24);
}

void put16(std::string* s, uint16_t v) {
  s->push_back(static_cast<char>(v & 0xff));
  s->push_back(static_cast<char>(v >> 8));
}

void put32(std::string* s, uint32_t v) {
  for (int i = 0; i < 4; i++) s->push_back(static_cast<char>((v >> (8 * i)) & 0xff));
}

#ifdef _WIN32
HANDLE g_frame = INVALID_HANDLE_VALUE;
#else
int g_frame = -1;
int g_in = 0;  // stdin, or a shared helper's connection
#endif
bool g_claimed = false;

// read_full reads exactly n bytes of the request stream. It returns n, 0 on EOF before any byte, or -1.
long read_full(uint8_t* p, size_t n, std::string* err) {
  size_t got = 0;
  while (got < n) {
#ifdef _WIN32
    unsigned want = static_cast<unsigned>(n - got > (1u << 30) ? (1u << 30) : n - got);
    int r = _read(0, p + got, want);
#else
    ssize_t r = read(g_in, p + got, n - got);
    if (r < 0 && errno == EINTR) continue;
#endif
    if (r < 0) {
      *err = std::string("reading a request: ") + std::strerror(errno);
      return -1;
    }
    if (r == 0) {
      if (got == 0) return 0;
      *err = "the request stream ended inside a frame";
      return -1;
    }
    got += static_cast<size_t>(r);
  }
  return static_cast<long>(got);
}

void flush_all() {
  std::cout.flush();
  std::cerr.flush();
  std::fflush(stdout);
  std::fflush(stderr);
}

void sleep_ms(uint32_t ms) {
#ifdef _WIN32
  Sleep(ms);
#else
  struct timespec ts;
  ts.tv_sec = ms / 1000;
  ts.tv_nsec = static_cast<long>(ms % 1000) * 1000000L;
  while (nanosleep(&ts, &ts) != 0 && errno == EINTR) {
  }
#endif
}

// write_stdout writes one line to stdout through each of the four routes C and C++ code takes,
// each line "<who>: <route>".
void write_stdout(const std::string& who) {
  std::printf("%s: printf\n", who.c_str());
  std::cout << who << ": cout" << std::endl;
  const std::string fw = who + ": fwrite\n";
  std::fwrite(fw.data(), 1, fw.size(), stdout);
  const std::string w = who + ": write\n";
#ifdef _WIN32
  int ignored = _write(1, w.data(), static_cast<unsigned>(w.size()));
#else
  ssize_t ignored = write(1, w.data(), w.size());
#endif
  (void)ignored;
}

void selftest_stdout(std::vector<std::string>* result) {
  write_stdout("selftest-stdout");
  std::string all(256, '\0');
  for (int i = 0; i < 256; i++) all[i] = static_cast<char>(i);
  result->push_back(all);
}

}  // namespace

bool decode_header(const uint8_t* p, Header* h, std::string* err) {
  uint32_t magic = get32(p);
  if (magic != kMagic) {
    *err = "bad magic";
    return false;
  }
  h->version = get16(p + 4);
  h->op = get16(p + 6);
  h->id = get32(p + 8);
  h->length = get32(p + 12);
  if (h->length > kMaxPayload) {
    *err = "payload length over the bound";
    return false;
  }
  return true;
}

bool decode_fields(const uint8_t* p, size_t n, std::vector<std::string>* fields, std::string* err) {
  fields->clear();
  while (n > 0) {
    if (fields->size() == kMaxFields) {
      *err = "too many fields";
      return false;
    }
    if (n < 4) {
      *err = "trailing bytes under a field's length prefix";
      return false;
    }
    uint32_t len = get32(p);
    p += 4;
    n -= 4;
    if (len > n) {
      *err = "field longer than the payload left";
      return false;
    }
    fields->emplace_back(reinterpret_cast<const char*>(p), len);
    p += len;
    n -= len;
  }
  return true;
}

bool decode(const uint8_t* p, size_t n, Frame* f, std::string* err) {
  if (n < kHeaderSize) {
    *err = "shorter than a header";
    return false;
  }
  Header h;
  if (!decode_header(p, &h, err)) return false;
  if (n - kHeaderSize != h.length) {
    *err = "payload length disagrees with the frame";
    return false;
  }
  f->version = h.version;
  f->op = h.op;
  f->id = h.id;
  return decode_fields(p + kHeaderSize, h.length, &f->fields, err);
}

bool encode(const Frame& f, std::string* out, std::string* err) {
  if (f.fields.size() > kMaxFields) {
    *err = "too many fields";
    return false;
  }
  uint64_t n = 0;
  for (const auto& fl : f.fields) {
    n += 4 + static_cast<uint64_t>(fl.size());
    if (n > kMaxPayload) {
      *err = "payload over the bound";
      return false;
    }
  }
  out->clear();
  out->reserve(kHeaderSize + n);
  put32(out, kMagic);
  put16(out, f.version);
  put16(out, f.op);
  put32(out, f.id);
  put32(out, static_cast<uint32_t>(n));
  for (const auto& fl : f.fields) {
    put32(out, static_cast<uint32_t>(fl.size()));
    out->append(fl);
  }
  return true;
}

bool claim(std::string* err) {
  if (g_claimed) return true;
  flush_all();
#ifdef _WIN32
  if (_setmode(0, _O_BINARY) == -1) {
    *err = "setting binary mode on stdin failed";
    return false;
  }
  int fd = _dup(1);
  if (fd < 0) {
    *err = "duplicating fd 1 failed";
    return false;
  }
  // _dup2 closes fd 1's original OS handle, so frames go through the duplicate's handle,
  // taken after the redirect, never a GetStdHandle value read before it.
  if (_dup2(2, 1) != 0) {
    *err = "pointing fd 1 at fd 2 failed";
    return false;
  }
  if (_setmode(fd, _O_BINARY) == -1) {
    *err = "setting binary mode on the frame descriptor failed";
    return false;
  }
  g_frame = reinterpret_cast<HANDLE>(_get_osfhandle(fd));
  if (g_frame == INVALID_HANDLE_VALUE) {
    *err = "the frame descriptor has no OS handle";
    return false;
  }
#else
  int fd = fcntl(1, F_DUPFD_CLOEXEC, 3);
  if (fd < 0) {
    *err = std::string("duplicating fd 1: ") + std::strerror(errno);
    return false;
  }
  if (dup2(2, 1) < 0) {
    *err = std::string("pointing fd 1 at fd 2: ") + std::strerror(errno);
    return false;
  }
  g_frame = fd;
#endif
  std::setvbuf(stdout, nullptr, _IONBF, 0);
  g_claimed = true;
  return true;
}

int read_frame(Frame* f, std::string* err) {
  uint8_t hb[kHeaderSize];
  long r = read_full(hb, kHeaderSize, err);
  if (r <= 0) return static_cast<int>(r);
  Header h;
  if (!decode_header(hb, &h, err)) return -1;
  std::string payload(h.length, '\0');
  if (h.length > 0) {
    r = read_full(reinterpret_cast<uint8_t*>(&payload[0]), h.length, err);
    if (r == 0) {
      *err = "the request stream ended inside a frame";
      return -1;
    }
    if (r < 0) return -1;
  }
  f->version = h.version;
  f->op = h.op;
  f->id = h.id;
  if (!decode_fields(reinterpret_cast<const uint8_t*>(payload.data()), payload.size(), &f->fields, err)) return -1;
  return 1;
}

bool write_frame(const Frame& f, std::string* err) {
  if (!g_claimed) {
    *err = "the frame descriptor is not claimed";
    return false;
  }
  std::string b;
  if (!encode(f, &b, err)) return false;
  size_t done = 0;
  while (done < b.size()) {
#ifdef _WIN32
    DWORD wrote = 0;
    DWORD want = static_cast<DWORD>(b.size() - done > (1u << 30) ? (1u << 30) : b.size() - done);
    if (!WriteFile(g_frame, b.data() + done, want, &wrote, nullptr)) {
      *err = "WriteFile on the frame descriptor failed";
      return false;
    }
#else
    ssize_t wrote = write(g_frame, b.data() + done, b.size() - done);
    if (wrote < 0 && errno == EINTR) continue;
    if (wrote < 0) {
      *err = std::string("writing a frame: ") + std::strerror(errno);
      return false;
    }
#endif
    done += static_cast<size_t>(wrote);
  }
  return true;
}

bool Capture::begin(std::string* err) {
  flush_all();
  if (file_ < 0) {
    const char* path = std::getenv("NATIVE_HELPER_CAPTURE");
#ifdef _WIN32
    std::string p;
    if (path != nullptr && *path != '\0') {
      p = path;
    } else {
      char dir[MAX_PATH + 1];
      DWORD n = GetTempPathA(sizeof dir, dir);
      if (n == 0 || n > MAX_PATH) {
        *err = "no temporary directory for the capture file";
        return false;
      }
      p = std::string(dir) + "feov-helper-capture-" + std::to_string(GetCurrentProcessId());
    }
    // The client owns a named capture file and reads it after a crash; the default one is the
    // helper's own and goes when the helper exits.
    int temporary = (path != nullptr && *path != '\0') ? 0 : _O_TEMPORARY;
    file_ = _open(p.c_str(), _O_RDWR | _O_CREAT | _O_TRUNC | _O_BINARY | _O_NOINHERIT | temporary, 0600);
#else
    if (path != nullptr && *path != '\0') {
      file_ = open(path, O_RDWR | O_CREAT | O_TRUNC | O_CLOEXEC, 0600);
    } else {
      std::FILE* t = std::tmpfile();
      if (t != nullptr) {
        file_ = fcntl(fileno(t), F_DUPFD_CLOEXEC, 3);
        std::fclose(t);
      }
    }
#endif
    if (file_ < 0) {
      *err = std::string("opening the capture file: ") + std::strerror(errno);
      return false;
    }
  }
#ifdef _WIN32
  if (_chsize(file_, 0) != 0 || _lseek(file_, 0, SEEK_SET) < 0) {
    *err = "truncating the capture file failed";
    return false;
  }
  saved_err_ = _dup(2);
  if (saved_err_ < 0 || _dup2(file_, 1) != 0 || _dup2(file_, 2) != 0) {
    *err = "pointing fd 1 and fd 2 at the capture file failed";
    return false;
  }
#else
  if (ftruncate(file_, 0) != 0 || lseek(file_, 0, SEEK_SET) < 0) {
    *err = std::string("truncating the capture file: ") + std::strerror(errno);
    return false;
  }
  saved_err_ = fcntl(2, F_DUPFD_CLOEXEC, 3);
  if (saved_err_ < 0 || dup2(file_, 1) < 0 || dup2(file_, 2) < 0) {
    *err = std::string("pointing fd 1 and fd 2 at the capture file: ") + std::strerror(errno);
    return false;
  }
#endif
  return true;
}

Capture::~Capture() {
#ifdef _WIN32
  if (file_ >= 0) _close(file_);
#else
  if (file_ >= 0) close(file_);
#endif
}

std::string Capture::end() {
  flush_all();
  std::string out;
  if (saved_err_ < 0) return out;
  // Only the last kStderrKeep bytes are read: a request that floods stderr must not push its
  // response past kMaxPayload.
#ifdef _WIN32
  _dup2(saved_err_, 2);
  _dup2(2, 1);
  _close(saved_err_);
  long long size = _lseeki64(file_, 0, SEEK_END);
  long long skip = size > static_cast<long long>(kStderrKeep) ? size - static_cast<long long>(kStderrKeep) : 0;
  _lseeki64(file_, skip, SEEK_SET);
  char buf[65536];
  int r;
  while ((r = _read(file_, buf, sizeof buf)) > 0) out.append(buf, static_cast<size_t>(r));
#else
  dup2(saved_err_, 2);
  dup2(2, 1);
  close(saved_err_);
  off_t size = lseek(file_, 0, SEEK_END);
  off_t skip = size > static_cast<off_t>(kStderrKeep) ? size - static_cast<off_t>(kStderrKeep) : 0;
  lseek(file_, skip, SEEK_SET);
  char buf[65536];
  ssize_t r;
  while ((r = read(file_, buf, sizeof buf)) > 0 || (r < 0 && errno == EINTR)) {
    if (r > 0) out.append(buf, static_cast<size_t>(r));
  }
#endif
  saved_err_ = -1;
  if (skip > 0) {
    out.insert(0, "frame: " + std::to_string(static_cast<long long>(skip)) + " earlier bytes of stderr dropped\n");
  }
  return out;
}

namespace {

// answer runs req's op under cap, which has begun, and is its response frame.
Frame answer(const Frame& req, const std::string& digest, const Handler& handler, Capture* cap) {
  std::vector<std::string> result;
  Status st = kOK;
  switch (req.op) {
    case kHandshake:
      result.push_back(digest);
      break;
    case kSelftestStdout:
      selftest_stdout(&result);
      break;
    case kSelftestSleep:
      if (req.fields.size() != 1 || req.fields[0].size() != 4) {
        st = kOpError;
        result.push_back("selftest-sleep takes one 4-byte field");
        break;
      }
      sleep_ms(get32(reinterpret_cast<const uint8_t*>(req.fields[0].data())));
      break;
    default:
      if (req.op >= kFirstHelperOp && handler) {
        st = handler(req.op, req.fields, &result);
      } else {
        st = kUnknownOp;
      }
      if (st == kUnknownOp) result.assign(1, "unknown op " + std::to_string(req.op));
  }
  Frame resp;
  resp.op = req.op;
  resp.id = req.id;
  resp.fields.reserve(2 + result.size());
  resp.fields.emplace_back(1, static_cast<char>(st));
  resp.fields.push_back(cap->end());
  for (auto& x : result) resp.fields.push_back(std::move(x));
  return resp;
}

#ifndef _WIN32

constexpr int kListener = 3, kLock = 4;
constexpr long long kLookMs = 500;  // how often the timer looks
constexpr long long kGapMs = 1000;  // two looks further apart than this were not both on time: the process was not running
constexpr int kClientSeconds = 5;   // one read or write on a connection

// Shared is what share was given, and what the serving loop tells the timer. The timer's thread reads
// it until the process ends, so it is never destroyed: a refusal that leaves through std::exit runs
// the destructors of every other static while that thread is still running.
struct Shared {
  long long idle_ms = 0, turn_ms = 0;
  int cores = 1;
  std::string digest, lock;
  // began is when the load or the turn now running began, or kNone between turns.
  static constexpr long long kNone = -1;
  std::atomic<long long> began{kNone};
  std::atomic<long long> answered{0};  // when an op was last answered ok; the start, before any
  std::atomic<bool> loaded{false};
};
Shared* g_shared = nullptr;

long long now_ms() {
  return std::chrono::duration_cast<std::chrono::milliseconds>(std::chrono::steady_clock::now().time_since_epoch()).count();
}

// holds_name reports whether the file at the lock's path is the one this process holds.
bool holds_name() {
  struct stat held, there;
  return fstat(kLock, &held) == 0 && stat(g_shared->lock.c_str(), &there) == 0 && held.st_ino == there.st_ino &&
         held.st_dev == there.st_dev;
}

// watch is the timer: the one thing that ends a shared helper besides a crash and the check of its digest. last is
// when the load began: this thread's own first look would come after a freeze that is over before it first runs.
void watch(long long last) {
  Shared& s = *g_shared;
  long long bound = Shared::kNone, frozen = 0;  // the load or turn last seen running, and the time in it the process was not
  for (;;) {
    sleep_ms(static_cast<uint32_t>(kLookMs));
    const long long now = now_ms(), began = s.began;
    if (began != bound) {
      bound = began;
      frozen = 0;
    }
    // After a gap, what began within kGapMs of the last look was running when the gap began. What began
    // later began after it, and gets its bound and not the frozen time as well.
    if (now - last > kGapMs && began != Shared::kNone && began <= last + kGapMs) frozen += now - last - kLookMs;
    last = now;
    // The clock comes before the disk: a disk that does not answer must not hold up an end already due.
    if (began != Shared::kNone && now - began - frozen > s.turn_ms) {
      if (!s.loaded) {
        std::fprintf(stderr, "the start ran past %lld ms\n", s.turn_ms);
        std::fflush(stderr);
      }
      _exit(1);
    }
    if (began == Shared::kNone && now - s.answered > s.idle_ms) _exit(0);
    if (!holds_name()) _exit(0);
  }
}

// drop_inherited closes every descriptor this process was started with but 0, 1, 2, the two it was
// handed, and the frame descriptor: a lock or a pipe of the shell the starting command ran in must not
// stay held for as long as this process lives.
void drop_inherited() {
  std::vector<int> fds;
  if (DIR* d = opendir("/dev/fd")) {
    while (const dirent* e = readdir(d)) {
      const int fd = std::atoi(e->d_name);
      if (fd != dirfd(d)) fds.push_back(fd);
    }
    closedir(d);
  } else {
    rlimit most{};
    const long long n = getrlimit(RLIMIT_NOFILE, &most) == 0 ? static_cast<long long>(std::min<rlim_t>(most.rlim_cur, 65536)) : 65536;
    for (int fd = 0; fd < n; fd++) fds.push_back(fd);
  }
  for (const int fd : fds) {
    if (fd > kLock && fd != g_frame) close(fd);
  }
}

// greet reads a connection's handshake, taking the capture's descriptor beside it, and answers it. The
// answer begins the command's turn.
bool greet(int conn, const std::string& digest, Capture* cap) {
  uint8_t hb[kHeaderSize];
  alignas(cmsghdr) char control[CMSG_SPACE(sizeof(int))];
  iovec io{hb, sizeof hb};
  msghdr m{};
  m.msg_iov = &io;
  m.msg_iovlen = 1;
  m.msg_control = control;
  m.msg_controllen = sizeof control;
  ssize_t n;
  do {
    n = recvmsg(conn, &m, 0);
  } while (n < 0 && errno == EINTR);
  if (n <= 0) return false;
  bool given = false;
  for (cmsghdr* c = CMSG_FIRSTHDR(&m); c != nullptr; c = CMSG_NXTHDR(&m, c)) {
    if (c->cmsg_level != SOL_SOCKET || c->cmsg_type != SCM_RIGHTS) continue;
    const size_t count = (c->cmsg_len - CMSG_LEN(0)) / sizeof(int);
    for (size_t i = 0; i < count; i++) {
      int fd;
      std::memcpy(&fd, CMSG_DATA(c) + i * sizeof fd, sizeof fd);
      if (given) {
        close(fd);
      } else {
        cap->use(fd);
        given = true;
      }
    }
  }
  std::string err;
  const size_t left = sizeof hb - static_cast<size_t>(n);
  if (left > 0 && read_full(hb + n, left, &err) != static_cast<long>(left)) return false;
  Header h;
  if (!decode_header(hb, &h, &err) || h.version != kVersion || h.op != kHandshake || h.length != 0) return false;
  Frame resp;
  resp.id = h.id;
  resp.fields = {std::string(1, static_cast<char>(kOK)), "", digest};
  g_shared->began = now_ms();
  if (!write_frame(resp, &err)) return false;
  futimens(kLock, nullptr);  // the waiting commands watch this time: a turn has begun
  // The name holds the digest every command of it accepts, so none of them can use this helper.
  if (digest != g_shared->digest) _exit(1);
  return true;
}

// serve_one serves one connection: the handshake, one request, its response.
void serve_one(int conn, const std::string& digest, const Handler& handler) {
  Capture cap;
  std::string err;
  Frame req;
  if (!greet(conn, digest, &cap) || read_frame(&req, &err) != 1 || req.version != kVersion || !cap.begin(&err)) return;
  const Frame resp = answer(req, digest, handler, &cap);
  const bool ok = resp.fields[0][0] == static_cast<char>(kOK);
  if (write_frame(resp, &err) && ok && req.op != kHandshake) g_shared->answered = now_ms();
}

[[noreturn]] void serve_shared(const std::string& digest, const Handler& handler) {
  flush_all();
  std::fputs("ready\n", stderr);
  std::fflush(stderr);
  if (const int null = open("/dev/null", O_RDWR); null >= 0) {
    dup2(null, 1);
    dup2(null, 2);
    if (null > 2) close(null);
  }
  g_shared->loaded = true;
  g_shared->answered = now_ms();
  g_shared->began = Shared::kNone;
  for (;;) {
    const int conn = accept(kListener, nullptr, nullptr);
    if (conn < 0) {
      if (errno != EINTR && errno != ECONNABORTED) sleep_ms(10);
      continue;
    }
    fcntl(conn, F_SETFD, FD_CLOEXEC);
    fcntl(conn, F_SETFL, fcntl(conn, F_GETFL) & ~O_NONBLOCK);
    const timeval bound{kClientSeconds, 0};
    setsockopt(conn, SOL_SOCKET, SO_RCVTIMEO, &bound, sizeof bound);
    setsockopt(conn, SOL_SOCKET, SO_SNDTIMEO, &bound, sizeof bound);
    g_in = g_frame = conn;
    serve_one(conn, digest, handler);
    g_shared->began = Shared::kNone;
    close(conn);
  }
}

#endif

}  // namespace

#ifdef _WIN32

bool share(std::string* err) {
  if (std::getenv("NATIVE_HELPER_SERVE") == nullptr) return true;
  *err = "NATIVE_HELPER_SERVE is set, and a helper is not shared on Windows";
  return false;
}

int cores() { return 1; }

#else

bool share(std::string* err) {
  const char* v = std::getenv("NATIVE_HELPER_SERVE");
  if (v == nullptr) return true;
  Shared* s = new Shared;
  std::istringstream in(v);
  std::string limits, exe, rest;
  if (!std::getline(in, limits) || !std::getline(in, exe) || !std::getline(in, s->lock) || std::getline(in, rest) || exe.empty() || s->lock.empty()) {
    *err = "NATIVE_HELPER_SERVE is not three lines: the limits, the executable's path, the lock's path";
    return false;
  }
  std::istringstream l(limits);
  if (!(l >> s->idle_ms >> s->turn_ms >> s->cores >> s->digest) || l >> rest || s->idle_ms <= 0 || s->turn_ms <= 0 || s->cores <= 0) {
    *err = "NATIVE_HELPER_SERVE's first line is not <idle ms> <turn ms> <cores> <digest>: " + limits;
    return false;
  }
  g_shared = s;
  drop_inherited();
  std::signal(SIGPIPE, SIG_IGN);
  fcntl(kListener, F_SETFL, fcntl(kListener, F_GETFL) & ~O_NONBLOCK);
  if (!holds_name()) _exit(0);
  const long long start = now_ms();
  s->began = s->answered = start;
  try {
    std::thread(watch, start).detach();
  } catch (const std::system_error& e) {
    *err = std::string("starting the timer: ") + e.what();
    return false;
  }
  return true;
}

int cores() { return g_shared == nullptr ? 1 : g_shared->cores; }

#endif

int serve(const std::string& digest, const Handler& handler) {
  std::string err;
  if (!claim(&err)) {
    std::fprintf(stderr, "frame: %s\n", err.c_str());
    return 2;
  }
#ifndef _WIN32
  if (g_shared != nullptr) serve_shared(digest, handler);
#endif
  // NATIVE_HELPER_SELFTEST_STDOUT makes the helper write to stdout outside any request: once here,
  // before the first request, and again after each response. Those writes reach stderr only
  // through claim()'s and Capture::end()'s fd 1 moves, which no request's capture covers.
  const char* outside = std::getenv("NATIVE_HELPER_SELFTEST_STDOUT");
  const bool selftest_outside = outside != nullptr && std::strcmp(outside, "1") == 0;
  if (selftest_outside) write_stdout("selftest-stdout before the first request");
  Capture cap;
  bool greeted = false;
  for (;;) {
    Frame req;
    int r = read_frame(&req, &err);
    if (r == 0) return 0;
    if (r < 0) {
      std::fprintf(stderr, "frame: %s\n", err.c_str());
      return 3;
    }
    // A request in another protocol version cannot be answered in a frame its sender reads, and a
    // first request that is not the handshake comes from a client that never checked this
    // helper's digest. Both end the helper with the reason on stderr.
    if (req.version != kVersion) {
      std::fprintf(stderr, "frame: request in protocol version %u, this helper speaks %u\n",
                   static_cast<unsigned>(req.version), static_cast<unsigned>(kVersion));
      return 6;
    }
    if (!greeted && req.op != kHandshake) {
      std::fprintf(stderr, "frame: the first request is op %u, not the handshake\n", static_cast<unsigned>(req.op));
      return 7;
    }
    greeted = true;
    if (!cap.begin(&err)) {
      std::fprintf(stderr, "frame: %s\n", err.c_str());
      return 4;
    }
    const Frame resp = answer(req, digest, handler, &cap);
    if (!write_frame(resp, &err)) {
      std::fprintf(stderr, "frame: %s\n", err.c_str());
      return 5;
    }
    if (selftest_outside) write_stdout("selftest-stdout between requests");
  }
}

}  // namespace frame
}  // namespace feov

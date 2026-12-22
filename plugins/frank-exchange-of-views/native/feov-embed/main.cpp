// main.cpp: the feov-embed native helper binary.
//
// Claims the frame descriptor (fd 1), loads gte-small.int8.tflite under LiteRT with the XNNPACK delegate, refuses at
// startup a model that is not the measured one (signatures.h), and answers vector embedding requests until stdin EOF.
// A refusal exits 1 before the handshake, its reason the last line written to stderr.
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <memory>
#include <string>
#include <vector>

#ifdef _WIN32
// windows.h defines min and max as macros, which break the LiteRT schema's min() and max() accessors.
#define NOMINMAX
#include <windows.h>
#else
#include <unistd.h>
#endif

#include "../frame/frame.h"
#include "signatures.h"
#include "tflite/kernels/register.h"

#ifndef FEOV_HELPER_DIGEST
#define FEOV_HELPER_DIGEST ""
#endif

namespace {

using namespace feov::embed;

enum EmbedOp : uint16_t {
  kEmbed = 16,
};

constexpr char kModel[] = "gte-small.int8.tflite";

// kNoDelegate, set to 1, builds the interpreter without the default XNNPACK delegate, so the startup plan check must
// refuse the model: the test of that refusal sets it. The shipped helper honours it too, and then only refuses.
constexpr char kNoDelegate[] = "NATIVE_HELPER_TEST_NO_DELEGATE";

std::string sha256_hex(const uint8_t* data, size_t len) {
  uint32_t h[8] = {
      0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
      0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
  };
  static const uint32_t k[64] = {
      0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
      0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
      0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
      0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
      0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
      0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
      0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
      0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
  };
  auto rotr = [](uint32_t x, uint32_t n) { return (x >> n) | (x << (32 - n)); };
  auto ch = [](uint32_t x, uint32_t y, uint32_t z) { return (x & y) ^ (~x & z); };
  auto maj = [](uint32_t x, uint32_t y, uint32_t z) { return (x & y) ^ (x & z) ^ (y & z); };
  auto sig0 = [&](uint32_t x) { return rotr(x, 2) ^ rotr(x, 13) ^ rotr(x, 22); };
  auto sig1 = [&](uint32_t x) { return rotr(x, 6) ^ rotr(x, 11) ^ rotr(x, 25); };
  auto gam0 = [&](uint32_t x) { return rotr(x, 7) ^ rotr(x, 18) ^ (x >> 3); };
  auto gam1 = [&](uint32_t x) { return rotr(x, 17) ^ rotr(x, 19) ^ (x >> 10); };

  std::vector<uint8_t> msg(data, data + len);
  uint64_t total_bits = static_cast<uint64_t>(len) * 8;
  msg.push_back(0x80);
  while ((msg.size() % 64) != 56) msg.push_back(0);
  for (int i = 7; i >= 0; i--) msg.push_back(static_cast<uint8_t>((total_bits >> (i * 8)) & 0xff));

  for (size_t chunk = 0; chunk < msg.size(); chunk += 64) {
    uint32_t w[64];
    for (int i = 0; i < 16; i++) {
      w[i] = (static_cast<uint32_t>(msg[chunk + i * 4]) << 24) |
             (static_cast<uint32_t>(msg[chunk + i * 4 + 1]) << 16) |
             (static_cast<uint32_t>(msg[chunk + i * 4 + 2]) << 8) |
             (static_cast<uint32_t>(msg[chunk + i * 4 + 3]));
    }
    for (int i = 16; i < 64; i++) {
      w[i] = gam1(w[i - 2]) + w[i - 7] + gam0(w[i - 15]) + w[i - 16];
    }
    uint32_t a = h[0], b = h[1], c = h[2], d = h[3];
    uint32_t e = h[4], f = h[5], g = h[6], cur_h = h[7];
    for (int i = 0; i < 64; i++) {
      uint32_t t1 = cur_h + sig1(e) + ch(e, f, g) + k[i] + w[i];
      uint32_t t2 = sig0(a) + maj(a, b, c);
      cur_h = g;
      g = f;
      f = e;
      e = d + t1;
      d = c;
      c = b;
      b = a;
      a = t1 + t2;
    }
    h[0] += a;
    h[1] += b;
    h[2] += c;
    h[3] += d;
    h[4] += e;
    h[5] += f;
    h[6] += g;
    h[7] += cur_h;
  }
  char hex_str[65];
  for (int i = 0; i < 8; i++) {
    std::snprintf(hex_str + i * 8, 9, "%08x", h[i]);
  }
  return std::string(hex_str, 64);
}

std::string get_executable_dir(const char* argv0) {
#ifdef _WIN32
  char buf[MAX_PATH];
  DWORD len = GetModuleFileNameA(NULL, buf, MAX_PATH);
  if (len > 0 && len < MAX_PATH) {
    std::string p(buf, len);
    size_t last_slash = p.find_last_of("\\/");
    if (last_slash != std::string::npos) {
      return p.substr(0, last_slash);
    }
  }
#else
  char buf[4096];
  ssize_t len = readlink("/proc/self/exe", buf, sizeof(buf) - 1);
  if (len > 0) {
    buf[len] = '\0';
    std::string p(buf);
    size_t last_slash = p.find_last_of('/');
    if (last_slash != std::string::npos) {
      return p.substr(0, last_slash);
    }
  }
#endif
  if (argv0 != nullptr) {
    std::string p(argv0);
    size_t last_slash = p.find_last_of("\\/");
    if (last_slash != std::string::npos) {
      return p.substr(0, last_slash);
    }
  }
  return ".";
}

bool read_entire_file(const std::string& path, std::vector<uint8_t>* out) {
  std::ifstream f(path, std::ios::binary | std::ios::ate);
  if (!f.is_open()) return false;
  std::streamsize size = f.tellg();
  if (size <= 0) return false;
  f.seekg(0, std::ios::beg);
  out->resize(static_cast<size_t>(size));
  if (!f.read(reinterpret_cast<char*>(out->data()), size)) {
    out->clear();
    return false;
  }
  return true;
}

}  // namespace

[[noreturn]] void feov::embed::refuse(const std::string& why) {
  std::fprintf(stderr, "feov-embed: %s\n", quote(why).c_str());
  std::fflush(stderr);
  std::exit(1);
}

int main(int argc, char** argv) {
  if (std::string err; !feov::frame::claim(&err)) {
    std::fprintf(stderr, "feov-embed: %s\n", err.c_str());
    return 1;
  }
  const char* argv0 = (argc > 0) ? argv[0] : nullptr;
  std::vector<std::string> candidates;
  const char* env_dir = std::getenv("NATIVE_HELPER_DIR");
  if (env_dir != nullptr && *env_dir != '\0') {
    std::string ed(env_dir);
    if (ed.back() == '/' || ed.back() == '\\') ed.pop_back();
    candidates.push_back(ed + "/" + kModel);
  }
  std::string exe_dir = get_executable_dir(argv0);
  candidates.push_back(exe_dir + "/" + kModel);
  candidates.push_back(kModel);

  std::vector<uint8_t> model_data;
  for (const auto& path : candidates) {
    if (read_entire_file(path, &model_data)) break;
  }
  if (model_data.empty()) {
    std::string tried;
    for (size_t i = 0; i < candidates.size(); ++i) tried += (i > 0 ? ", " : "") + candidates[i];
    refuse(std::string("could not load model ") + kModel + " (tried: " + tried + ")");
  }

  // Once per helper process: the handshake reports it, and no request reads or hashes the file again.
  const std::string model_sha = sha256_hex(model_data.data(), model_data.size());

  // model_data outlives the model, which reads it in place.
  auto model = load(reinterpret_cast<const char*>(model_data.data()), model_data.size());
  const char* knob = std::getenv(kNoDelegate);
  std::unique_ptr<tflite::Interpreter> ip;
  if (knob != nullptr && std::strcmp(knob, "1") == 0) {
    tflite::ops::builtin::BuiltinOpResolverWithoutDefaultDelegates resolver;
    ip = start(*model, resolver);
  } else {
    tflite::ops::builtin::BuiltinOpResolver resolver;
    ip = start(*model, resolver);
  }

  auto handler = [](uint16_t op, const std::vector<std::string>& args, std::vector<std::string>* result) -> feov::frame::Status {
    if (op != kEmbed) {
      return feov::frame::kUnknownOp;
    }
    auto refused = [result](std::string why) {
      result->clear();
      result->push_back("feov-embed: " + why);
      return feov::frame::kOpError;
    };
    if (args.empty() || (args.size() % 2 != 0)) {
      return refused("embed request requires non-empty 2N arguments (ids and mask pairs)");
    }
    const size_t num_texts = args.size() / 2;
    result->reserve(num_texts);
    std::vector<float> vec;
    std::vector<int64_t> ids, mask;
    for (size_t i = 0; i < num_texts; ++i) {
      const std::string& ids_bytes = args[2 * i];
      const std::string& mask_bytes = args[2 * i + 1];
      if (ids_bytes.size() != mask_bytes.size() || ids_bytes.size() % sizeof(int64_t) != 0) {
        return refused("ids and mask must have identical length and be multiples of 8 bytes");
      }
      const size_t n_tokens = ids_bytes.size() / sizeof(int64_t);
      if (n_tokens == 0) {
        return refused("cannot embed 0 tokens");
      }
      if (n_tokens > (size_t)kMaxIds) {
        return refused("a text of " + std::to_string(n_tokens) + " ids is over " + std::to_string(kMaxIds) + "; the client truncates");
      }
      ids.resize(n_tokens);
      mask.resize(n_tokens);
      std::memcpy(ids.data(), ids_bytes.data(), ids_bytes.size());
      std::memcpy(mask.data(), mask_bytes.data(), mask_bytes.size());
      vec.clear();
      if (std::string why = embed(ids.data(), mask.data(), n_tokens, vec); !why.empty()) {
        return refused(why);
      }
      result->push_back(std::string(reinterpret_cast<const char*>(vec.data()), vec.size() * sizeof(float)));
    }
    return feov::frame::kOK;
  };

  return feov::frame::serve(FEOV_HELPER_DIGEST, {model_sha}, handler);
}

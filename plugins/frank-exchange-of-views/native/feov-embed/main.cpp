// main.cpp: the feov-embed native helper binary.
//
// Claims the frame descriptor (fd 1), holds the model file the client names to the sha256 the client pins before
// anything parses it, loads it under LiteRT with the XNNPACK delegate, refuses at startup a model that is not the
// measured one (signatures.h), and answers vector embedding requests: one command's until stdin EOF, or, as a shared
// helper, every command's until it has been idle for its limit (frame.h's share). A refusal exits 1 before the
// handshake, its reason the last line written to stderr.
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

#include "../frame/frame.h"
#include "sha256.h"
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

// kNoDelegate, set to 1, builds the interpreter without the default XNNPACK delegate, so the startup plan check must
// refuse the model: the test of that refusal sets it. The shipped helper honours it too, and then only refuses.
constexpr char kNoDelegate[] = "NATIVE_HELPER_TEST_NO_DELEGATE";

bool is_sha256(const std::string& s) {
  if (s.size() != 64) return false;
  for (char c : s) {
    if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'))) return false;
  }
  return true;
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
  if (std::string err; !feov::frame::claim(&err) || !feov::frame::share(&err)) {
    std::fprintf(stderr, "feov-embed: %s\n", err.c_str());
    return 1;
  }
  // The client starts the helper with the model's path and the sha256 it pins for it (nativehelper's
  // client.go). The file's bytes are hashed and held to that pin before anything parses them.
  if (argc != 3) {
    refuse("started with " + std::to_string(argc > 0 ? argc - 1 : 0) +
           " arguments; the client starts it with the model's path and the sha256 it pins for the model");
  }
  const std::string path = argv[1], pin = argv[2];
  if (!is_sha256(pin)) refuse("the pinned sha256 " + pin + " is not 64 lowercase hex digits");
  std::vector<uint8_t> model_data;
  if (!read_entire_file(path, &model_data)) refuse("could not read the model " + path);
  if (const std::string got = sha256_hex(model_data.data(), model_data.size()); got != pin) {
    refuse(path + " has sha256 " + got + ", and the client pins " + pin + "; the model is not parsed");
  }

  // model_data outlives the model, which reads it in place.
  auto model = load(reinterpret_cast<const char*>(model_data.data()), model_data.size());
  const char* knob = std::getenv(kNoDelegate);
  std::unique_ptr<tflite::Interpreter> ip;
  if (knob != nullptr && std::strcmp(knob, "1") == 0) {
    tflite::ops::builtin::BuiltinOpResolverWithoutDefaultDelegates resolver;
    ip = start(*model, resolver, feov::frame::cores());
  } else {
    tflite::ops::builtin::BuiltinOpResolver resolver;
    ip = start(*model, resolver, feov::frame::cores());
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

  return feov::frame::serve(FEOV_HELPER_DIGEST, handler);
}

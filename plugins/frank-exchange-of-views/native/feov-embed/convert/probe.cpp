// probe.cpp: the model under the engine feov-embed runs it on, on one release target, before the model is released.
//
//   probe <model> <result.json> < ids > vectors
//
// stdin: one text per line, its token ids as decimal integers. stdout: per text, 384 float32 (little-endian), the last
// hidden state mean-pooled over the real tokens and L2-normalized. <result.json> records what each check found and is
// written before any exit. The probe makes the helper's startup checks, from the helper's own signatures.h, and exits 1
// on the first refusal, so a model this leg passes is one the helper serves on this target.
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <iostream>
#include <iterator>
#include <memory>
#include <sstream>
#include <string>
#include <vector>
#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#endif

#include "../signatures.h"
#include "tflite/kernels/register.h"

namespace {

using namespace feov::embed;

std::string result_path;
size_t model_bytes = 0;
std::string refusal;

// What result.json holds: what each check found. A check not reached is absent, never false.
bool write_result() {
  std::ofstream o(result_path, std::ios::binary);
  o << "{\n \"model_bytes\": " << model_bytes;
  if (checks.verifying_load >= 0) o << ",\n \"verifying_load\": " << (checks.verifying_load ? "true" : "false");
  if (checks.no_outside_data >= 0) o << ",\n \"no_outside_data\": " << (checks.no_outside_data ? "true" : "false");
  if (!refusal.empty()) o << ",\n \"refusal\": " << quote(refusal);
  o << ",\n \"signatures\": [";
  for (size_t i = 0; i < checks.signatures.size(); i++) {
    const Signature& s = checks.signatures[i];
    o << (i ? "," : "") << "\n  {\"key\": " << quote(s.key) << ", \"length\": " << s.length;
    if (s.planned) {
      o << ", \"plan\": {\"nodes\": " << s.nodes << ", \"delegate_nodes\": " << s.delegate_nodes << ", \"outside\": [";
      for (size_t j = 0; j < s.outside.size(); j++) o << (j ? ", " : "") << quote(s.outside[j]);
      o << "]}";
    }
    o << "}";
  }
  o << "\n ]\n}\n";
  o.close();
  return (bool)o;
}

}  // namespace

[[noreturn]] void feov::embed::refuse(const std::string& why) {
  refusal = why;
  write_result();
  std::fprintf(stderr, "probe: %s\n", quote(why).c_str());
  std::exit(1);
}


int main(int argc, char** argv) {
#ifdef _WIN32
  _setmode(_fileno(stdout), _O_BINARY);
#endif
  if (argc != 3) {
    std::fprintf(stderr, "usage: probe <model> <result.json> < ids > vectors\n");
    return 2;
  }
  result_path = argv[2];
  std::vector<std::vector<int64_t>> texts;
  for (std::string line; std::getline(std::cin, line);) {
    std::istringstream s(line);
    std::vector<int64_t> ids;
    for (int64_t v; s >> v;) ids.push_back(v);
    if (ids.empty()) refuse("text " + std::to_string(texts.size()) + " has no ids");
    texts.push_back(std::move(ids));
  }

  const auto t0 = std::chrono::steady_clock::now();
  std::ifstream f(argv[1], std::ios::binary);
  if (!f) refuse(std::string("cannot read ") + argv[1]);
  const std::vector<char> bytes((std::istreambuf_iterator<char>(f)), std::istreambuf_iterator<char>());
  model_bytes = bytes.size();
  auto model = load(bytes.data(), bytes.size());
  tflite::ops::builtin::BuiltinOpResolver resolver;
  auto ip = start(*model, resolver, 1);  // one core, as a private child runs it
  const auto t1 = std::chrono::steady_clock::now();

  std::vector<float> all;
  for (auto& ids : texts) {
    const std::vector<int64_t> mask(ids.size(), 1);
    if (std::string why = embed(ids.data(), mask.data(), ids.size(), all); !why.empty()) refuse(why);
  }
  const auto t2 = std::chrono::steady_clock::now();
  if (std::fwrite(all.data(), sizeof(float), all.size(), stdout) != all.size() || std::fflush(stdout) != 0) refuse("writing the vectors failed");
  if (!write_result()) {
    std::fprintf(stderr, "probe: writing %s failed\n", argv[2]);
    return 1;
  }
  using S = std::chrono::duration<double>;
  std::fprintf(stderr, "model %zu bytes; load and allocation %.3f s; %zu texts in %.3f s on one thread\n", bytes.size(),
               S(t1 - t0).count(), texts.size(), S(t2 - t1).count());
  return 0;
}

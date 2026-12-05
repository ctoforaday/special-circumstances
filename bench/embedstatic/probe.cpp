// embed-static probe: one static binary per engine (ENGINE_LITERT or ENGINE_CT2), fed token ids, as feov-embed is.
//
//   probe <model> [threads=1] [mode] [param] < ids.txt > vectors.f32
//
// <model> is a directory or a file; mode and param select how LiteRT reads it (below) and are ignored by CT2.
// stdin: one sequence per line, token ids as decimal integers separated by spaces (tokenized on Linux with the
// Hugging Face tokenizer, outside every timer). stdout: per sequence, 384 float32 (little-endian), mean-pooled over the
// real tokens and L2-normalized. stderr: engine lines, then one timing line. Timing excludes model load and a warm-up
// on the first three sequences, as the Python bench (idsio.bench) does; pooling is inside the timer there and here.
#include <chrono>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <map>
#include <cstdlib>
#include <iostream>
#include <memory>
#include <sstream>
#include <string>
#include <vector>
#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#else
#include <sys/resource.h>
#endif

[[noreturn]] static void die(const std::string& m) {
  std::fprintf(stderr, "probe: %s\n", m.c_str());
  std::exit(1);
}

// hidden() returns the [n, dim] last hidden state for one sequence of n real tokens.
struct Engine {
  virtual ~Engine() = default;
  virtual std::vector<float> hidden(const std::vector<int64_t>& ids, size_t& dim) = 0;
};

#if defined(ENGINE_LITERT)
#include <algorithm>
#include <cstring>
#include <filesystem>
#include <set>

#include "tflite/core/subgraph.h"
#include "tflite/interpreter.h"
#include "tflite/kernels/register.h"
#include "tflite/model_builder.h"
#include "tflite/signature_runner.h"

// LiteRT. A model is one or more units, each a signature of an interpreter, chosen by <mode>:
//   files  <dir> <L,L,...>  one fixed-length file per bucket, gte-small.<L>.dyn8.tflite (the 8-file baseline is
//                           64..512; fewer buckets take a subset). A sequence runs in the smallest bucket that holds it.
//   sigs   <file>           one file holding one signature per fixed length; the same selection.
//   resize <file> <G>       one signature whose inputs are resized to the sequence length rounded up to a multiple of
//                           G (G=1: the exact length, no padding) and reallocated, inside the timer.
// Padding is [PAD]=0 with a zero mask; pooling covers the real tokens only. Inputs are matched to (ids, mask) by
// sorted signature input name, as litert.py does. Every (unit, length) that runs logs its subgraph's execution plan
// once: the delegated node is the XNNPACK kernel, so a builtin fallback after a resize shows as a different plan.
struct LiteRT : Engine {
  struct Unit {
    tflite::Interpreter* ip;
    std::string key;
    int sg, len;  // len: the unit's fixed length (files, sigs) or its current resized length (resize)
    tflite::SignatureRunner* run;
    std::vector<std::string> ins;
    std::string out;
  };
  tflite::ops::builtin::BuiltinOpResolver resolver;
  std::vector<std::unique_ptr<tflite::FlatBufferModel>> models;
  std::vector<std::unique_ptr<tflite::Interpreter>> interps;
  std::vector<Unit> u;
  int gran = 0;  // resize granularity; 0 for fixed-length units
  int resizes = 0;
  std::set<std::pair<size_t, int>> logged;

  tflite::Interpreter* load(const std::string& p, int threads) {
    std::error_code ec;
    auto sz = std::filesystem::file_size(p, ec);
    if (ec) die("cannot stat " + p);
    std::string base = std::filesystem::path(p).filename().string();
    std::fprintf(stderr, "litert model file=%s bytes=%llu\n", base.c_str(), (unsigned long long)sz);
    auto m = tflite::FlatBufferModel::BuildFromFile(p.c_str());
    if (!m) die("cannot load " + p);
    tflite::InterpreterBuilder builder(*m, resolver);
    builder.SetNumThreads(threads);
    std::unique_ptr<tflite::Interpreter> ip;
    if (builder(&ip) != kTfLiteOk || !ip) die("InterpreterBuilder failed for " + p);
    // Interpreter::AllocateTensors applies the lazy default delegate (XNNPACK) to every subgraph; SignatureRunner's
    // does not.
    if (ip->AllocateTensors() != kTfLiteOk) die("Interpreter::AllocateTensors failed for " + p);
    std::fprintf(stderr, "litert file=%s subgraphs=%zu signatures=%zu\n", base.c_str(), ip->subgraphs_size(),
                 ip->signature_keys().size());
    models.push_back(std::move(m));
    interps.push_back(std::move(ip));
    return interps.back().get();
  }

  void add(tflite::Interpreter* ip, const std::string& key) {
    Unit k;
    k.ip = ip;
    k.key = key;
    k.sg = ip->GetSubgraphIndexFromSignature(key.c_str());
    k.run = ip->GetSignatureRunner(key.c_str());
    if (!k.run || k.sg < 0) die("no signature runner for " + key);
    if (k.run->AllocateTensors() != kTfLiteOk) die("AllocateTensors failed for signature " + key);
    for (auto n : k.run->input_names()) k.ins.push_back(n);
    std::sort(k.ins.begin(), k.ins.end());
    if (k.ins.size() != 2) die("want 2 inputs in signature " + key);
    k.out = k.run->output_names()[0];
    auto* t = k.run->input_tensor(k.ins[0].c_str());
    if (t->dims->size != 2) die("want rank-2 inputs in signature " + key);
    k.len = t->dims->data[1];
    std::string sig;
    if (t->dims_signature)
      for (int i = 0; i < t->dims_signature->size; i++) sig += (i ? "," : "") + std::to_string(t->dims_signature->data[i]);
    std::fprintf(stderr, "litert unit key=%s subgraph=%d len=%d shape_signature=[%s] inputs=%s,%s type=%d output=%s\n",
                 key.c_str(), k.sg, k.len, sig.c_str(), k.ins[0].c_str(), k.ins[1].c_str(), (int)t->type, k.out.c_str());
    u.push_back(std::move(k));
  }

  LiteRT(const std::string& path, int threads, const std::string& mode, const std::string& param) {
    if (mode == "files") {
      std::istringstream s(param.empty() ? "64,128,192,256,320,384,448,512" : param);
      std::string L;
      while (std::getline(s, L, ',')) {
        auto* ip = load(path + "/gte-small." + L + ".dyn8.tflite", threads);
        auto keys = ip->signature_keys();
        if (keys.size() != 1) die("want 1 signature in bucket " + L);
        add(ip, *keys[0]);
        if (u.back().len != std::atoi(L.c_str())) die("bucket " + L + " has length " + std::to_string(u.back().len));
      }
    } else if (mode == "sigs") {
      auto* ip = load(path, threads);
      for (auto* k : ip->signature_keys()) add(ip, *k);
    } else if (mode == "resize") {
      gran = std::atoi(param.c_str());
      if (gran < 1) die("resize wants a granularity >= 1");
      auto* ip = load(path, threads);
      auto keys = ip->signature_keys();
      if (keys.size() != 1) die("resize wants 1 signature");
      add(ip, *keys[0]);
    } else {
      die("unknown litert mode " + mode);
    }
    if (u.empty()) die("no units");
    std::sort(u.begin(), u.end(), [](const Unit& a, const Unit& b) { return a.len < b.len; });
    std::fprintf(stderr, "litert mode=%s units=%zu threads=%d gran=%d\n", mode.c_str(), u.size(), threads, gran);
    // One call per bucket length outside the timer, so no bucket's first run (or the largest resize) is timed.
    size_t dim;
    for (int L = 64; L <= 512; L += 64)
      if (gran || std::any_of(u.begin(), u.end(), [&](const Unit& k) { return k.len == L; }))
        hidden(std::vector<int64_t>((size_t)L, 101), dim);
  }

  void plan(size_t ui, int L) {
    if (!logged.insert({ui, L}).second) return;
    auto& k = u[ui];
    const tflite::Subgraph* s = k.ip->subgraph(k.sg);
    std::map<std::string, int> ran;
    for (int i : s->execution_plan()) {
      auto* nr = s->node_and_registration(i);
      ran[nr->second.custom_name ? nr->second.custom_name : "builtin:" + std::to_string(nr->second.builtin_code)]++;
    }
    std::fprintf(stderr, "litert plan unit=%s len=%d execution_plan=%zu of nodes=%zu:", k.key.c_str(), L,
                 s->execution_plan().size(), s->nodes_size());
    for (auto& [n, c] : ran) std::fprintf(stderr, " %s x%d", n.c_str(), c);
    std::fprintf(stderr, "\n");
  }

  static void fill(TfLiteTensor* t, const std::vector<int64_t>& v, int L, bool mask) {
    size_t n = v.size();
    for (int i = 0; i < L; i++) {
      int64_t x = (size_t)i < n ? (mask ? 1 : v[(size_t)i]) : 0;
      if (t->type == kTfLiteInt64) t->data.i64[i] = x;
      else if (t->type == kTfLiteInt32) t->data.i32[i] = (int32_t)x;
      else die("unexpected input type " + std::to_string((int)t->type));
    }
  }

  std::vector<float> hidden(const std::vector<int64_t>& ids, size_t& dim) override {
    size_t n = ids.size(), ui = 0;
    if (n > 512) die("sequence longer than 512");
    if (gran) {
      int L = std::min(512, (int)((n + gran - 1) / gran) * gran);
      auto& k = u[0];
      if (k.len != L) {
        for (auto& name : k.ins)
          if (k.run->ResizeInputTensor(name.c_str(), {1, L}) != kTfLiteOk)
            die("ResizeInputTensor " + name + " to " + std::to_string(L) + " failed");
        if (k.run->AllocateTensors() != kTfLiteOk) die("AllocateTensors after resize to " + std::to_string(L) + " failed");
        k.len = L;
        resizes++;
      }
    } else {
      while (ui < u.size() && (size_t)u[ui].len < n) ui++;
      if (ui == u.size()) die("sequence of " + std::to_string(n) + " longer than the largest unit");
    }
    auto& k = u[ui];
    plan(ui, k.len);
    fill(k.run->input_tensor(k.ins[0].c_str()), ids, k.len, false);
    fill(k.run->input_tensor(k.ins[1].c_str()), ids, k.len, true);
    if (k.run->Invoke() != kTfLiteOk) die("Invoke failed at length " + std::to_string(k.len));
    const TfLiteTensor* o = k.run->output_tensor(k.out.c_str());
    if (o->type != kTfLiteFloat32 || o->dims->size != 3 || o->dims->data[1] != k.len) die("unexpected output");
    dim = (size_t)o->dims->data[2];
    return std::vector<float>(o->data.f, o->data.f + n * dim);
  }
  ~LiteRT() override { std::fprintf(stderr, "litert resizes=%d\n", resizes); }
};
static std::unique_ptr<Engine> make(const std::string& model, int threads, const std::string& mode,
                                    const std::string& param) {
  return std::make_unique<LiteRT>(model, threads, mode.empty() ? "files" : mode, param);
}

#elif defined(ENGINE_CT2)
#include "ctranslate2/devices.h"
#include "ctranslate2/encoder.h"

// CTranslate2: the converted encoder, compute_type int8 (int8 weights; activations quantized on the fly).
struct CT2 : Engine {
  std::unique_ptr<ctranslate2::Encoder> enc;
  CT2(const std::string& dir, int threads) {
    ctranslate2::ReplicaPoolConfig cfg;
    cfg.num_threads_per_replica = (size_t)threads;
    enc = std::make_unique<ctranslate2::Encoder>(dir, ctranslate2::Device::CPU, ctranslate2::ComputeType::INT8,
                                                 std::vector<int>{0}, false, cfg);
    std::fprintf(stderr, "ct2 compute_type=int8 threads=%d\n", threads);
  }
  std::vector<float> hidden(const std::vector<int64_t>& ids, size_t& dim) override {
    std::vector<std::vector<size_t>> batch(1);
    for (auto x : ids) batch[0].push_back((size_t)x);
    auto out = enc->forward_batch_async(batch).get();
    auto& h = out.last_hidden_state;
    if (h.rank() != 3) die("unexpected last_hidden_state rank");
    dim = (size_t)h.dim(2);
    auto f = h.dtype() == ctranslate2::DataType::FLOAT32 ? h.to_vector<float>() : h.to_float32().to_vector<float>();
    f.resize(ids.size() * dim);
    return f;
  }
};
static std::unique_ptr<Engine> make(const std::string& dir, int threads, const std::string&, const std::string&) {
  return std::make_unique<CT2>(dir, threads);
}

#else
#error "define ENGINE_LITERT or ENGINE_CT2"
#endif

int main(int argc, char** argv) {
#ifdef _WIN32
  _setmode(_fileno(stdout), _O_BINARY);
#endif
  if (argc < 2) die("usage: probe <model> [threads] [mode] [param] < ids.txt > vectors.f32");
  int threads = argc > 2 ? std::atoi(argv[2]) : 1;
  std::string mode = argc > 3 ? argv[3] : "", param = argc > 4 ? argv[4] : "";
  std::vector<std::vector<int64_t>> seqs;
  std::string line;
  while (std::getline(std::cin, line)) {
    std::istringstream s(line);
    std::vector<int64_t> ids;
    long long v;
    while (s >> v) ids.push_back(v);
    if (!ids.empty()) seqs.push_back(std::move(ids));
  }
  auto t0 = std::chrono::steady_clock::now();
  auto e = make(argv[1], threads, mode, param);
  double load = std::chrono::duration<double>(std::chrono::steady_clock::now() - t0).count();
  size_t dim = 0;
  for (size_t i = 0; i < 3 && i < seqs.size(); i++) e->hidden(seqs[i], dim);
  std::vector<float> all;
  auto t1 = std::chrono::steady_clock::now();
  for (auto& ids : seqs) {
    auto h = e->hidden(ids, dim);
    size_t n = ids.size();
    std::vector<double> acc(dim, 0.0);
    for (size_t i = 0; i < n; i++)
      for (size_t d = 0; d < dim; d++) acc[d] += h[i * dim + d];
    double norm = 0;
    for (auto& x : acc) { x /= (double)n; norm += x * x; }
    norm = std::sqrt(norm);
    for (size_t d = 0; d < dim; d++) all.push_back(norm > 0 ? (float)(acc[d] / norm) : 0.f);
  }
  double secs = std::chrono::duration<double>(std::chrono::steady_clock::now() - t1).count();
  std::fwrite(all.data(), sizeof(float), all.size(), stdout);
  std::fflush(stdout);
  e.reset();
  long long rss_kb = -1;
#ifndef _WIN32
  struct rusage ru;
  if (getrusage(RUSAGE_SELF, &ru) == 0) {
#ifdef __APPLE__
    rss_kb = (long long)ru.ru_maxrss / 1024;  // bytes on macOS
#else
    rss_kb = (long long)ru.ru_maxrss;  // kilobytes on Linux
#endif
  }
#endif
  std::fprintf(stderr, "load=%.2fs n=%zu threads=%d secs=%.3f per_s=%.2f ms_each=%.1f dim=%zu maxrss_kb=%lld\n", load,
               seqs.size(), threads, secs, seqs.size() / secs, secs * 1000 / seqs.size(), dim, rss_kb);
  return 0;
}

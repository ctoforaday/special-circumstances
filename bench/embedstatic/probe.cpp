// embed-static probe: one static binary per engine (ENGINE_LITERT or ENGINE_CT2), fed token ids, as feov-embed is.
//
//   probe <model_dir> [threads=1] < ids.txt > vectors.f32
//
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

#include "tflite/interpreter.h"
#include "tflite/kernels/register.h"
#include "tflite/model_builder.h"
#include "tflite/signature_runner.h"

// LiteRT: litert-torch converts at fixed lengths, one model per 64-token bucket up to 512 (bench/embed/py/litert.py).
// A sequence runs in the smallest bucket that holds it, padded with [PAD]=0 and a zero mask; pooling covers the real
// tokens only. Inputs are matched to (ids, mask) by sorted signature input name, as litert.py does.
struct LiteRT : Engine {
  struct Bucket {
    int len;
    std::unique_ptr<tflite::FlatBufferModel> model;
    std::unique_ptr<tflite::Interpreter> interp;
    tflite::SignatureRunner* run;
    std::vector<std::string> ins;
    std::string out;
  };
  std::vector<Bucket> b;

  LiteRT(const std::string& dir, int threads) {
    for (int L = 64; L <= 512; L += 64) {
      Bucket k;
      k.len = L;
      std::string p = dir + "/gte-small." + std::to_string(L) + ".dyn8.tflite";
      k.model = tflite::FlatBufferModel::BuildFromFile(p.c_str());
      if (!k.model) die("cannot load " + p);
      tflite::ops::builtin::BuiltinOpResolver resolver;
      tflite::InterpreterBuilder builder(*k.model, resolver);
      builder.SetNumThreads(threads);
      if (builder(&k.interp) != kTfLiteOk || !k.interp) die("InterpreterBuilder failed for " + p);
      // Interpreter::AllocateTensors applies the lazy default delegate (XNNPACK); SignatureRunner's does not.
      if (k.interp->AllocateTensors() != kTfLiteOk) die("Interpreter::AllocateTensors failed for " + p);
      auto keys = k.interp->signature_keys();
      if (keys.empty()) die("no signature in " + p);
      k.run = k.interp->GetSignatureRunner(keys[0]->c_str());
      if (!k.run) die("no signature runner in " + p);
      if (k.run->AllocateTensors() != kTfLiteOk) die("AllocateTensors failed for " + p);
      for (auto n : k.run->input_names()) k.ins.push_back(n);
      std::sort(k.ins.begin(), k.ins.end());
      if (k.ins.size() != 2) die("want 2 inputs in " + p);
      k.out = k.run->output_names()[0];
      if (L == 64 || L == 512) {
        std::fprintf(stderr, "litert L=%d signature=%s inputs=%s,%s output=%s nodes=%zu threads=%d\n", L,
                     keys[0]->c_str(), k.ins[0].c_str(), k.ins[1].c_str(), k.out.c_str(), k.interp->nodes_size(),
                     threads);
        for (auto& n : k.ins) {
          auto* t = k.run->input_tensor(n.c_str());
          std::fprintf(stderr, "litert input %s type=%d\n", n.c_str(), (int)t->type);
        }
        // What runs: the execution plan after delegation (a delegated node is the XNNPACK kernel), and the builtin
        // operator codes of every node, the list a reduced op resolver would need.
        auto& plan = k.interp->execution_plan();
        std::map<std::string, int> ran, ops;
        for (int i : plan) {
          auto* nr = k.interp->node_and_registration(i);
          ran[nr->second.custom_name ? nr->second.custom_name : "builtin:" + std::to_string(nr->second.builtin_code)]++;
        }
        for (size_t i = 0; i < k.interp->nodes_size(); i++) {
          auto* nr = k.interp->node_and_registration((int)i);
          ops[nr->second.custom_name ? nr->second.custom_name : std::to_string(nr->second.builtin_code)]++;
        }
        std::fprintf(stderr, "litert L=%d execution_plan=%zu of nodes=%zu:", L, plan.size(), k.interp->nodes_size());
        for (auto& [n, c] : ran) std::fprintf(stderr, " %s x%d", n.c_str(), c);
        std::fprintf(stderr, "\nlitert L=%d builtin codes:", L);
        for (auto& [n, c] : ops) std::fprintf(stderr, " %s x%d", n.c_str(), c);
        std::fprintf(stderr, "\n");
      }
      b.push_back(std::move(k));
    }
    // One call per bucket outside the timer, so no bucket's first run is timed (litert.py does the same).
    size_t dim;
    for (auto& k : b) hidden(std::vector<int64_t>((size_t)k.len, 101), dim);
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
    size_t n = ids.size();
    Bucket* k = nullptr;
    for (auto& c : b)
      if ((size_t)c.len >= n) { k = &c; break; }
    if (!k) die("sequence longer than 512");
    fill(k->run->input_tensor(k->ins[0].c_str()), ids, k->len, false);
    fill(k->run->input_tensor(k->ins[1].c_str()), ids, k->len, true);
    if (k->run->Invoke() != kTfLiteOk) die("Invoke failed");
    const TfLiteTensor* o = k->run->output_tensor(k->out.c_str());
    if (o->type != kTfLiteFloat32 || o->dims->size != 3) die("unexpected output");
    dim = (size_t)o->dims->data[2];
    return std::vector<float>(o->data.f, o->data.f + n * dim);
  }
};
static std::unique_ptr<Engine> make(const std::string& dir, int threads) { return std::make_unique<LiteRT>(dir, threads); }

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
static std::unique_ptr<Engine> make(const std::string& dir, int threads) { return std::make_unique<CT2>(dir, threads); }

#else
#error "define ENGINE_LITERT or ENGINE_CT2"
#endif

int main(int argc, char** argv) {
#ifdef _WIN32
  _setmode(_fileno(stdout), _O_BINARY);
#endif
  if (argc < 2) die("usage: probe <model_dir> [threads] < ids.txt > vectors.f32");
  int threads = argc > 2 ? std::atoi(argv[2]) : 1;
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
  auto e = make(argv[1], threads);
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
  std::fprintf(stderr, "load=%.2fs n=%zu threads=%d secs=%.3f per_s=%.2f ms_each=%.1f dim=%zu\n", load, seqs.size(),
               threads, secs, seqs.size() / secs, secs * 1000 / seqs.size(), dim);
  return 0;
}

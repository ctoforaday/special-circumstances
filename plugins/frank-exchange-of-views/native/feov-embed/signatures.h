// signatures.h: the model under LiteRT, as feov-embed serves it and as the conversion recipe's probe
// (convert/probe.cpp) runs it before the model is released. Both include this file, so the model the
// probe passes on a target is one the helper serves there.
//
// The model is one flatbuffer of fixed-length signatures, each taking `input_ids` and `attention_mask`
// shaped [1, L] and giving `last_hidden_state` shaped [1, L, 384]. A text of n ids runs on the
// smallest signature with L >= n, padded with [PAD] (0) under a zero mask; the padding rows are never
// pooled.
//
// Each program defines refuse(), which ends it: every check here that fails calls it with the reason.
// The reason, and every other string the model or the engine's messages can carry, is printed through
// quote().
#ifndef FEOV_EMBED_SIGNATURES_H
#define FEOV_EMBED_SIGNATURES_H

#include <algorithm>
#include <cmath>
#include <cstdarg>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <map>
#include <memory>
#include <string>
#include <vector>

#include "tflite/core/api/error_reporter.h"
#include "tflite/core/subgraph.h"
#include "tflite/interpreter.h"
#include "tflite/interpreter_builder.h"
#include "tflite/model_builder.h"
#include "tflite/schema/schema_generated.h"
#include "tflite/signature_runner.h"

namespace feov::embed {

constexpr int kDim = 384, kMaxIds = 512;
inline const char kIds[] = "input_ids", kMask[] = "attention_mask", kOut[] = "last_hidden_state";

// refuse ends the program with why as its reason. Each program that includes this file defines it.
[[noreturn]] void refuse(const std::string& why);

struct Signature {
  std::string key;
  int length = 0;
  bool planned = false;
  size_t nodes = 0;
  int delegate_nodes = 0;
  std::vector<std::string> outside;  // the op of every node left outside the XNNPACK delegate
  tflite::SignatureRunner* run = nullptr;
};

// What the checks found, in the order they run. A check not reached is -1, never false.
struct Checks {
  int verifying_load = -1, no_outside_data = -1;
  std::vector<Signature> signatures;  // by length, once check_structure has run
};
inline Checks checks;

// A string of the model or the engine as one line of printable ASCII: JSON, with no `#`. A CI runner
// acts on a log line that starts with `::` or holds `##[` anywhere, so no string the model can choose
// is printed raw.
inline std::string quote(const std::string& s) {
  std::string q = "\"";
  for (unsigned char c : s) {
    if (c == '"' || c == '\\') {
      q += '\\';
      q += (char)c;
    } else if (c < 0x20 || c >= 0x7f || c == '#') {
      char b[8];
      std::snprintf(b, sizeof b, "\\u%04x", c);
      q += b;
    } else {
      q += (char)c;
    }
  }
  return q + "\"";
}

// TFLite's last error, which names what a failed load, build or allocation refused. Each message is
// printed, quoted, as it arrives.
struct LastError : tflite::ErrorReporter {
  std::string text = "no message";
  int Report(const char* format, va_list args) override {
    char b[1024];
    std::vsnprintf(b, sizeof b, format, args);
    text = b;
    std::fprintf(stderr, "tflite: %s\n", quote(text).c_str());
    return 0;
  }
};
inline LastError tflite_error;

inline std::string op_name(const TfLiteRegistration& r) {
  if (r.custom_name && (r.builtin_code == tflite::BuiltinOperator_CUSTOM || r.builtin_code == tflite::BuiltinOperator_DELEGATE))
    return r.custom_name;
  return tflite::EnumNameBuiltinOperator((tflite::BuiltinOperator)r.builtin_code);
}

// The pinned model has no need of data stored outside the flatbuffer, so a model that places any there is refused.
inline void check_outside_data(const tflite::Model& m) {
  auto outside = [](const std::string& what) {
    checks.no_outside_data = 0;
    refuse("data outside the flatbuffer: " + what);
  };
  if (!m.subgraphs() || m.subgraphs()->size() == 0) refuse("the model has no subgraph");
  if (m.buffers())
    for (unsigned i = 0; i < m.buffers()->size(); i++)
      if (m.buffers()->Get(i)->offset() != 0) outside("buffer " + std::to_string(i) + " sets offset");
  for (unsigned g = 0; g < m.subgraphs()->size(); g++) {
    const auto* s = m.subgraphs()->Get(g);
    const std::string in = " of subgraph " + std::to_string(g);
    if (s->operators())
      for (unsigned i = 0; i < s->operators()->size(); i++)
        if (s->operators()->Get(i)->large_custom_options_offset() != 0)
          outside("operator " + std::to_string(i) + in + " sets large_custom_options_offset");
    if (s->tensors())
      for (unsigned i = 0; i < s->tensors()->size(); i++)
        if (s->tensors()->Get(i)->external_buffer() != 0)
          outside("tensor " + std::to_string(i) + in + " sets external_buffer");
  }
  checks.no_outside_data = 1;
}

// load is the verifying load of the model's bytes, which must outlive the model, then the outside-data
// check. No extra verifier: tflite::Verify wants each constant's buffer to be exactly its tensor's size,
// and the conversion's merge points shorter constants into a longer buffer.
inline std::unique_ptr<tflite::FlatBufferModel> load(const char* bytes, size_t n) {
  auto model = tflite::FlatBufferModel::VerifyAndBuildFromBuffer(bytes, n, nullptr, &tflite_error);
  checks.verifying_load = model ? 1 : 0;
  if (!model) refuse("the verifying load refused the model: " + tflite_error.text);
  check_outside_data(*model->GetModel());
  return model;
}

// build is the interpreter over the resolver, on up to cores threads. Their number does not change a byte of a vector
// (vecembed's TestCoresDoNotChangeTheBytes).
inline std::unique_ptr<tflite::Interpreter> build(const tflite::FlatBufferModel& model, const tflite::OpResolver& resolver, int cores) {
  std::unique_ptr<tflite::Interpreter> ip;
  tflite::InterpreterBuilder builder(model, resolver);
  if (builder.SetNumThreads(cores) != kTfLiteOk || builder(&ip) != kTfLiteOk || !ip) refuse("interpreter build failed: " + tflite_error.text);
  return ip;
}

inline std::string shape(const TfLiteIntArray* d) {
  std::string s = "[";
  for (int i = 0; i < d->size; i++) s += (i ? ", " : "") + std::to_string(d->data[i]);
  return s + "]";
}

// The declared signatures, read from the interpreter once it is built: no runner is taken and nothing is
// allocated, so a model is refused for the property it breaks and not by a message from inside allocation.
inline void check_structure(const tflite::Interpreter& ip) {
  for (const std::string* key : ip.signature_keys()) {
    const std::string sig = "signature " + *key + ": ";
    const int g = ip.GetSubgraphIndexFromSignature(key->c_str());
    if (g < 0 || (size_t)g >= ip.subgraphs_size()) refuse(sig + "its subgraph index " + std::to_string(g) + " is out of range");
    const tflite::Subgraph* s = ip.subgraph(g);
    if (!s) refuse(sig + "subgraph " + std::to_string(g) + " is missing");
    const std::map<std::string, uint32_t>&ins = ip.signature_inputs(key->c_str()), &outs = ip.signature_outputs(key->c_str());
    for (auto* io : {&ins, &outs})
      for (auto& [name, index] : *io)
        if (index >= s->tensors_size())
          refuse(sig + (io == &ins ? "input " : "output ") + name + ": its tensor index " + std::to_string(index) + " is out of range");
    if (ins.size() != 2) refuse(sig + std::to_string(ins.size()) + " inputs, want 2");
    int length = 0;
    for (const char* name : {kIds, kMask}) {
      auto it = ins.find(name);
      if (it == ins.end()) refuse(sig + "no input named " + name);
      const TfLiteTensor* t = s->tensor((int)it->second);
      if (!t || !t->dims) refuse(sig + name + " has no shape");
      if (t->dims->size != 2 || t->dims->data[0] != 1 || t->dims->data[1] < 1)
        refuse(sig + name + " has shape " + shape(t->dims) + ", want [1, L]");
      if (t->type != kTfLiteInt32 && t->type != kTfLiteInt64)
        refuse(sig + name + " has type " + TfLiteTypeGetName(t->type) + ", want INT32 or INT64");
      if (length && t->dims->data[1] != length)
        refuse(sig + name + " has length " + std::to_string(t->dims->data[1]) + " and " + kIds + " " + std::to_string(length));
      length = t->dims->data[1];
    }
    if (outs.size() != 1) refuse(sig + std::to_string(outs.size()) + " outputs, want 1");
    if (outs.begin()->first != kOut) refuse(sig + "its output is named " + outs.begin()->first + ", want " + kOut);
    const TfLiteTensor* o = s->tensor((int)outs.begin()->second);
    if (!o || !o->dims) refuse(sig + kOut + " has no shape");
    if (o->type != kTfLiteFloat32) refuse(sig + kOut + " has type " + TfLiteTypeGetName(o->type) + ", want FLOAT32");
    if (o->dims->size != 3 || o->dims->data[0] != 1 || o->dims->data[1] != length || o->dims->data[2] != kDim)
      refuse(sig + kOut + " has shape " + shape(o->dims) + ", want [1, " + std::to_string(length) + ", " + std::to_string(kDim) + "]");
    Signature r;
    r.key = *key;
    r.length = length;
    checks.signatures.push_back(r);
  }
  auto& all = checks.signatures;
  std::sort(all.begin(), all.end(), [](const Signature& a, const Signature& b) { return a.length < b.length; });
  for (size_t i = 1; i < all.size(); i++)
    if (all[i].length == all[i - 1].length)
      refuse("signatures " + all[i - 1].key + " and " + all[i].key + " have the same length " + std::to_string(all[i].length));
  if (all.empty() || all.back().length != kMaxIds)
    refuse("the largest signature length is " + std::to_string(all.empty() ? 0 : all.back().length) + ", want " + std::to_string(kMaxIds));
}

inline size_t id_bytes(const TfLiteTensor* t) { return t->type == kTfLiteInt64 ? 8 : 4; }

// The tensor has data, and at least the bytes the caller touches: a kernel can resize its output, so the
// declared shape is not the allocated size.
inline std::string unbacked(const TfLiteTensor* t, size_t bytes) {
  if (!t) return "is missing";
  if (!t->data.raw) return "has no data";
  if (t->bytes < bytes) return "holds " + std::to_string(t->bytes) + " bytes, want " + std::to_string(bytes);
  return "";
}

// allocate allocates every signature, once.
inline void allocate(tflite::Interpreter& ip) {
  // This applies the default delegate, XNNPACK, to every subgraph and allocates the primary one.
  if (TfLiteStatus s = ip.AllocateTensors(); s != kTfLiteOk)
    refuse("allocation failed: status " + std::to_string((int)s) + ", " + tflite_error.text);
  for (Signature& s : checks.signatures) {
    s.run = ip.GetSignatureRunner(s.key.c_str());
    if (!s.run) refuse("allocation failed: signature " + s.key + " has no runner");
    if (TfLiteStatus st = s.run->AllocateTensors(); st != kTfLiteOk)
      refuse("allocation failed: signature " + s.key + ": status " + std::to_string((int)st) + ", " + tflite_error.text);
  }
  for (Signature& s : checks.signatures) {
    for (const char* name : {kIds, kMask}) {
      const TfLiteTensor* t = s.run->input_tensor(name);
      const std::string bad = unbacked(t, t ? (size_t)s.length * id_bytes(t) : 0);
      if (!bad.empty()) refuse("signature " + s.key + ": after allocation, " + name + " " + bad);
    }
    const std::string bad = unbacked(s.run->output_tensor(kOut), (size_t)s.length * kDim * sizeof(float));
    if (!bad.empty()) refuse("signature " + s.key + ": after allocation, " + kOut + " " + bad);
  }
}

// Every heavy op runs inside the XNNPACK delegate's node: TFLite's own kernels give plausible vectors,
// slowly, so a fallback must not pass silently. Every signature's plan is recorded, and printed, before
// the first refusal.
inline void check_plans(const tflite::Interpreter& ip) {
  std::string heavy;
  for (Signature& s : checks.signatures) {
    const tflite::Subgraph* g = ip.subgraph(ip.GetSubgraphIndexFromSignature(s.key.c_str()));
    s.nodes = g->nodes_size();
    for (int i : g->execution_plan()) {
      const auto* node = g->node_and_registration(i);
      if (!node) refuse("signature " + s.key + ": its plan names node " + std::to_string(i) + ", which does not exist");
      const std::string op = op_name(node->second);
      if (node->second.builtin_code == tflite::BuiltinOperator_DELEGATE && op == "TfLiteXNNPackDelegate") {
        s.delegate_nodes++;
        continue;
      }
      s.outside.push_back(op);
      const int code = node->second.builtin_code;
      if (heavy.empty() && (code == tflite::BuiltinOperator_FULLY_CONNECTED || code == tflite::BuiltinOperator_BATCH_MATMUL ||
                            code == tflite::BuiltinOperator_QUANTIZE || code == tflite::BuiltinOperator_DEQUANTIZE))
        heavy = "signature " + s.key + ": " + op + " (node " + std::to_string(i) + ") runs outside the XNNPACK delegate";
    }
    s.planned = true;
    std::string out;
    for (auto& o : s.outside) out += " " + quote(o);
    std::fprintf(stderr, "plan %s length=%d nodes=%zu XNNPACK=%d outside=%zu:%s\n", quote(s.key).c_str(), s.length, s.nodes,
                 s.delegate_nodes, s.outside.size(), out.c_str());
  }
  if (!heavy.empty()) refuse(heavy);
}

// start is every startup check, in order, over a loaded model: the interpreter's build, the declared
// signatures, allocation and the tensors' sizes, then the plan.
inline std::unique_ptr<tflite::Interpreter> start(const tflite::FlatBufferModel& model, const tflite::OpResolver& resolver, int cores) {
  auto ip = build(model, resolver, cores);
  check_structure(*ip);
  allocate(*ip);
  check_plans(*ip);
  return ip;
}

// embed appends one text's vector to out: n ids and their mask run on the smallest signature that holds
// them, and the rows the mask marks are mean-pooled and L2-normalised. It returns why it could not, or "".
inline std::string embed(const int64_t* ids, const int64_t* mask, size_t n, std::vector<float>& out) {
  auto it = std::find_if(checks.signatures.begin(), checks.signatures.end(), [&](const Signature& s) { return (size_t)s.length >= n; });
  if (it == checks.signatures.end()) return "a text of " + std::to_string(n) + " ids is longer than the largest signature";
  Signature& s = *it;
  const std::string sig = "signature " + quote(s.key) + ": ";
  for (const char* name : {kIds, kMask}) {
    TfLiteTensor* t = s.run->input_tensor(name);
    const std::string bad = unbacked(t, t ? (size_t)s.length * id_bytes(t) : 0);
    if (!bad.empty()) return sig + "before the fill, " + name + " " + bad;
    const int64_t* src = name == kIds ? ids : mask;
    for (size_t i = 0; i < (size_t)s.length; i++) {  // [PAD] is 0, with a zero mask
      const int64_t x = i < n ? src[i] : 0;
      if (t->type == kTfLiteInt64) {
        t->data.i64[i] = x;
      } else {
        if (x < INT32_MIN || x > INT32_MAX) return "text position " + std::to_string(i) + ": " + name + " " + std::to_string(x) + " is outside int32";
        t->data.i32[i] = (int32_t)x;
      }
    }
  }
  if (s.run->Invoke() != kTfLiteOk) return sig + "invoke failed: " + quote(tflite_error.text);
  const TfLiteTensor* o = s.run->output_tensor(kOut);
  const std::string bad = o && o->type != kTfLiteFloat32 ? "is not FLOAT32" : unbacked(o, n * kDim * sizeof(float));
  if (!bad.empty()) return sig + "after the invoke, " + kOut + " " + bad;
  double acc[kDim] = {0}, norm = 0;
  size_t pooled = 0;
  for (size_t i = 0; i < n; i++) {  // the padding rows are never pooled
    if (mask[i] == 0) continue;
    pooled++;
    for (int d = 0; d < kDim; d++) acc[d] += o->data.f[i * kDim + d];
  }
  for (double& x : acc) {
    x /= (double)(pooled ? pooled : 1);
    norm += x * x;
  }
  norm = std::sqrt(norm);
  for (double x : acc) out.push_back(norm > 0 ? (float)(x / norm) : 0.f);
  return "";
}

}  // namespace feov::embed

#endif

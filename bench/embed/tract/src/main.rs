// Embeds pre-tokenized text with tract running the ONNX export of gte-small.
// Usage: embtract <model.onnx> <input.ids.jsonl> <output.bin> <threads>
// Input lines are {"ids":[...]}; the attention mask is all ones (one sequence per call, no padding).
// Prints one line with per_s; timing excludes model load/optimisation and a 3-text warm-up.
// Writes little-endian float32 L2-normalised mean-pooled vectors, one per input line.
// The same source builds for wasm32-wasip1, where tract runs single-threaded.
use std::io::{BufRead, BufReader, BufWriter, Write};
use std::time::Instant;
use tract_onnx::prelude::*;
use tract_onnx::tract_core::dims;
use tract_onnx::tract_core::internal::format_err;

fn main() -> TractResult<()> {
    let a: Vec<String> = std::env::args().collect();
    if a.len() != 5 {
        eprintln!("usage: embtract <model.onnx> <input.ids.jsonl> <output.bin> <threads>");
        std::process::exit(2);
    }
    let threads: usize = a[4].parse()?;
    #[cfg(not(target_family = "wasm"))]
    if threads > 1 {
        tract_linalg::multithread::set_default_executor(tract_linalg::multithread::Executor::multithread(threads));
    }
    #[cfg(target_family = "wasm")]
    let threads = { let _ = threads; 1usize };

    let t0 = Instant::now();
    // The graphs state symbolic batch and sequence shapes in outputs and value_info; batch is fixed at 1 here.
    let model = tract_onnx::onnx().with_ignore_output_shapes(true).with_ignore_value_info(true).model_for_path(&a[1])?;
    let s = model.sym("S");
    let plan = model
        .with_input_fact(0, i64::fact(dims!(1, s.clone())).into())?
        .with_input_fact(1, i64::fact(dims!(1, s)).into())?
        .into_optimized()?
        .into_runnable()?;
    let load = t0.elapsed().as_secs_f64();

    let mut ids: Vec<Vec<i64>> = Vec::new();
    for line in BufReader::new(std::fs::File::open(&a[2])?).lines() {
        let line = line?;
        if line.trim().is_empty() {
            continue;
        }
        let v: serde_json::Value = serde_json::from_str(&line).map_err(|e| format_err!("{e}"))?;
        let row = v["ids"].as_array().ok_or_else(|| format_err!("no ids"))?;
        ids.push(row.iter().map(|x| x.as_i64().unwrap()).collect());
    }

    let embed = |v: &Vec<i64>| -> TractResult<Vec<f32>> {
        let n = v.len();
        let x = Tensor::from_shape(&[1, n], v.as_slice())?;
        let m = Tensor::from_shape(&[1, n], vec![1i64; n].as_slice())?;
        let out = plan.run(tvec!(x.into(), m.into()))?;
        let h = out[0].to_plain_array_view::<f32>()?;
        let d = h.shape()[2];
        let mut e = vec![0f64; d];
        for t in 0..n {
            for j in 0..d {
                e[j] += h[[0, t, j]] as f64;
            }
        }
        let norm = e.iter().map(|x| x * x).sum::<f64>().sqrt().max(1e-12);
        Ok(e.iter().map(|x| (x / norm) as f32).collect())
    };

    for v in ids.iter().take(3) {
        embed(v)?;
    }
    let t1 = Instant::now();
    let mut vecs = Vec::with_capacity(ids.len());
    for v in &ids {
        vecs.push(embed(v)?);
    }
    let secs = t1.elapsed().as_secs_f64();

    let mut w = BufWriter::new(std::fs::File::create(&a[3])?);
    for e in &vecs {
        for x in e {
            w.write_all(&x.to_le_bytes())?;
        }
    }
    w.flush()?;
    let n = ids.len() as f64;
    println!(
        "tract={} target={} threads={} load={:.2}s n={} secs={:.2} per_s={:.2} ms_each={:.1}",
        "0.23.10",
        std::env::consts::ARCH,
        threads,
        load,
        ids.len(),
        secs,
        n / secs,
        secs * 1000.0 / n
    );
    Ok(())
}

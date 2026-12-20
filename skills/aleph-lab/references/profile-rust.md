# Rust Performance Profiling Playbook (`aleph-lab` `profile` mode)

On-demand stack guide for `interlab:aleph-lab` `profile` mode. Runs **without** `interlab` MCP.

## Safety & Hygiene First

- **Copy/disposable instance only:** Never attach `perf`, `samply`, or alloc profilers to live production binaries or live data directories.
- **Profiles are secret:** Flamegraphs, `perf.data`, `dhat-heap.json`, and `heaptrack.*.zst` files can contain memory contents, arguments, or symbol/path details. Store them in an untracked temp directory (e.g., `mktemp -d`), never commit them, and never paste raw dumps into PRs or external uploaders.
- **Exact workload + output-equality check:** Capture a deterministic input fixture and verify identical output (`diff -u` or `sha256sum`) before and after any optimization.

## 1. Build Release-with-Debuginfo (Never Profile `--debug`)

Unoptimized debug builds distort hot paths (inlining, bounds checks, iterator fusion). Add a dedicated profiling profile in `Cargo.toml` (or temporarily enable `debug = true` on `[profile.release]`):

```toml
[profile.profiling]
inherits = "release"
debug = true       # keeps line tables & symbols without disabling LLVM opts
strip = "none"
```

For cleaner stack unwinds on Linux/macOS without DWARF overhead:

```bash
RUSTFLAGS="-C force-frame-pointers=yes" cargo build --profile profiling --bin <target>
```

## 2. CPU Profiling (`cargo flamegraph` / `perf` / `samply`)

Pick the best tool available on the host:

- **`samply` (Linux & macOS, ergonomic local UI):**
  ```bash
  samply record --save-only -o "$PROF_DIR/profile.json.gz" -- \
    ./target/profiling/<target> <fixed-workload-args>
  ```
- **`cargo flamegraph` (Linux `perf` / macOS DTrace):**
  ```bash
  cargo flamegraph --profile profiling --bin <target> \
    -o "$PROF_DIR/flamegraph.svg" -- <fixed-workload-args>
  ```
- **`perf record` (Linux CLI-only / headless):**
  ```bash
  perf record -F 999 --call-graph dwarf -o "$PROF_DIR/perf.data" -- \
    ./target/profiling/<target> <fixed-workload-args>
  perf report -i "$PROF_DIR/perf.data" --stdio --percent-limit 1.0 | head -n 60
  ```

**What to look for:**
- High **self-time** in a single function (tight loops, hashing, parsing, regex, crypto).
- High **inclusive-time** under `malloc`/`free`/`realloc`, `memcpy`, `serde`, or `std::sync` mutex contention.
- System-call spikes (`read`/`write` unbuffered I/O — check for missing `BufReader`/`BufWriter`).

## 3. Allocation & Heap Profiling (`dhat` / `heaptrack`)

Use when RSS grows, GC-like tail latency appears from allocator churn, or CPU profiles show time spent in `malloc`/`drop`:

- **`heaptrack` (Linux, zero code changes):**
  ```bash
  heaptrack -o "$PROF_DIR/heaptrack" ./target/profiling/<target> <fixed-workload-args>
  heaptrack_print "$PROF_DIR/heaptrack.zst" --print-peaks yes --print-allocators yes | head -n 80
  ```
- **`dhat` (`dhat-rs`, cross-platform exact allocation call stacks):**
  1. Add `dhat` behind a Cargo feature flag (e.g., `dhat-heap`) so release builds stay untouched.
  2. Gate `#[global_allocator] static ALLOC: dhat::Alloc = dhat::Alloc;` and `let _profiler = dhat::Profiler::new_heap();` behind `#[cfg(feature = "dhat-heap")]`.
  3. Run with `--profile profiling --features dhat-heap` against the fixed fixture and inspect `dhat-heap.json` for:
     - **Total bytes / total blocks** (allocation churn: short-lived `String`/`Vec` clones in hot loops).
     - **At t-gmax** (peak RSS driver: oversized buffers or retained structures).
     - **At t-end** (leaks / unbounded caches).

## 4. Microbenchmarks (`criterion`)

Once CPU/alloc profiling names a single hot function, isolate it with `criterion` to measure sub-millisecond changes reliably:

```rust
use criterion::{black_box, criterion_group, criterion_main, Criterion};

fn bench_hot_fn(c: &mut Criterion) {
    let input = load_fixed_fixture();
    c.bench_function("hot_fn", |b| b.iter(|| hot_fn(black_box(&input))));
}
```

```bash
cargo bench --bench <bench_name> -- --save-baseline before
# After candidate edit:
cargo bench --bench <bench_name> -- --baseline before
```

Always wrap inputs/outputs in `std::hint::black_box` (or `criterion::black_box`) so LLVM cannot constant-fold the work away.

## 5. Correctness Parity & Handoff to `aleph-lab`

Produce a repeatable wrapper script (e.g., `interlab.sh`) that:
1. Runs the exact same workload on the disposable fixture.
2. Checks output equality against the golden baseline output (exit non-zero on any mismatch).
3. Emits machine-readable metrics (baseline p50/p95/p99 or RSS/allocs):
   ```bash
   METRIC latency_p95_ms=42.8
   METRIC max_rss_kb=68120
   ```
4. Delete `$PROF_DIR` raw profiles after extracting summary numbers, then hand off the named bottleneck, baseline, and benchmark command to `aleph-lab`'s optimization loop.

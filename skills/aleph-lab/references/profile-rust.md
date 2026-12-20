# Rust Performance Profiling Playbook (`aleph-lab` `profile` mode)

On-demand stack guide for `interlab:aleph-lab` `profile` mode. Runs **without** `interlab` MCP.

## Safety & Hygiene First

- **Copy/disposable instance only:** Never attach `perf`, `samply`, or alloc profilers to live production binaries or live data directories.
- **Profiles are secret:** Flamegraphs, `perf.data`, `dhat-heap.json`, and `heaptrack.*.zst` files can contain memory contents, arguments, or symbol/path details. Write **every** artifact (including intermediate `perf.data` and `dhat-heap.json`) inside an untracked temp directory, never commit them, never paste raw dumps into PRs, and never upload them externally.
- **Exact workload + output-equality check:** Capture a deterministic input fixture and verify identical full output (`diff -u` or `sha256sum`) before and after any optimization.

Create **one** untracked temp directory at the start of a profiling session (many agent shells do not persist environment variables across commands — re-export the **same** literal `PROF_DIR` path in each new shell instead of calling `mktemp -d` again, so the final `rm -rf "${PROF_DIR:?}"` removes every capture):

```bash
REPO_DIR="$(pwd)"
PROF_DIR="$(mktemp -d)"
export PROF_DIR
```

## 1. Build Release-with-Debuginfo (Never Profile `--debug`)

Unoptimized debug builds distort hot paths (inlining, bounds checks, iterator fusion). Add a dedicated profiling profile in `Cargo.toml` (or temporarily enable `debug = true` on `[profile.release]`):

```toml
[profile.profiling]
inherits = "release"
debug = true       # keeps line tables & symbols without disabling LLVM opts
strip = "none"
```

Build with frame pointers enabled so low-overhead stack unwinding (`--call-graph fp`) works cleanly:

```bash
RUSTFLAGS="-C force-frame-pointers=yes" cargo build --profile profiling --bin <target>
```

## 2. CPU Profiling (`cargo flamegraph` / `perf` / `samply`)

Pick the best tool available on the host, keeping all raw outputs inside `${PROF_DIR:?}`:

- **`samply` (Linux & macOS, local profile viewer):**
  ```bash
  samply record --save-only -o "${PROF_DIR:?}/profile.json.gz" -- \
    "$REPO_DIR/target/profiling/<target>" <fixed-workload-args>
  ```
- **`cargo flamegraph` (Linux `perf` / macOS DTrace):**
  Run from `${PROF_DIR:?}` with `--manifest-path` so Linux `perf.data` is written inside `${PROF_DIR:?}` instead of the repo working directory:
  ```bash
  (cd "${PROF_DIR:?}" && cargo flamegraph \
    --manifest-path "$REPO_DIR/Cargo.toml" \
    --profile profiling --bin <target> \
    -o "${PROF_DIR:?}/flamegraph.svg" -- <fixed-workload-args>)
  ```
- **`perf record` (Linux CLI-only / headless):**
  Match `-C force-frame-pointers=yes` with `--call-graph fp` (fall back to `--call-graph dwarf` only if frame pointers are unavailable in system libs):
  ```bash
  perf record -F 999 --call-graph fp -o "${PROF_DIR:?}/perf.data" -- \
    "$REPO_DIR/target/profiling/<target>" <fixed-workload-args>
  perf report -i "${PROF_DIR:?}/perf.data" --stdio --percent-limit 1.0 | head -n 60
  ```

**What to look for:**
- High **self-time** in a single function (tight loops, hashing, parsing, regex, crypto).
- High **inclusive-time** under `malloc`/`free`/`realloc`, `memcpy`, `serde`, or `std::sync` mutex contention.
- System-call spikes (`read`/`write` unbuffered I/O — check for missing `BufReader`/`BufWriter`).

## 3. Allocation & Heap Profiling (`dhat` / `heaptrack`)

Use when RSS grows, tail latency spikes from allocator churn, or CPU profiles show time spent in `malloc`/`drop`:

- **`heaptrack` (Linux, zero code changes):**
  ```bash
  heaptrack -o "${PROF_DIR:?}/heaptrack" \
    "$REPO_DIR/target/profiling/<target>" <fixed-workload-args>
  heaptrack_print "${PROF_DIR:?}/heaptrack.zst" --print-peaks yes --print-allocators yes | head -n 80
  ```
- **`dhat` (`dhat-rs`, cross-platform exact allocation call stacks):**
  1. Add `dhat` behind a Cargo feature flag (e.g., `dhat-heap`) so release builds stay untouched.
  2. Gate `#[global_allocator] static ALLOC: dhat::Alloc = dhat::Alloc;` behind `#[cfg(feature = "dhat-heap")]` and direct output into `$PROF_DIR` via `Profiler::builder().file_name(...)` (**do not** use `Profiler::new_heap()`, which writes `dhat-heap.json` into the current repo directory):
     ```rust
     #[cfg(feature = "dhat-heap")]
     let _profiler = {
         let prof_dir = std::env::var("PROF_DIR").expect("PROF_DIR must be set");
         dhat::Profiler::builder()
             .file_name(std::path::Path::new(&prof_dir).join("dhat-heap.json"))
             .build()
     };
     ```
  3. Run with `PROF_DIR="${PROF_DIR:?}" cargo run --profile profiling --features dhat-heap -- <fixed-workload-args>` and inspect `${PROF_DIR:?}/dhat-heap.json` for:
     - **Total bytes / total blocks** (allocation churn: short-lived `String`/`Vec` clones in hot loops).
     - **At t-gmax** (peak RSS driver: oversized buffers or retained structures).
     - **At t-end** (leaks / unbounded caches).

## 4. Microbenchmarks (`criterion`)

Once CPU/alloc profiling names a single hot function, isolate it with `criterion` to measure sub-millisecond changes reliably:

```rust
use std::hint::black_box;
use criterion::{criterion_group, criterion_main, Criterion};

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

Always wrap inputs/outputs in `std::hint::black_box` so LLVM cannot constant-fold the work away.

## 5. Correctness Parity, Cleanup & Handoff to `aleph-lab`

Package the workload into a repeatable script (e.g., `interlab.sh`) that:
1. Runs the exact same workload on the disposable fixture.
2. Verifies full output equality against the golden baseline output (exit non-zero on any mismatch).
3. Emits machine-readable metrics (baseline p50/p95/p99 or RSS/allocs):
   ```bash
   METRIC latency_p95_ms=42.8
   METRIC max_rss_kb=68120
   ```
4. Clean up raw profiles after extracting summary numbers:
   ```bash
   rm -rf "${PROF_DIR:?}"
   ```
5. Hand off the named bottleneck, baseline, and benchmark command to `aleph-lab`'s optimization loop (or stop after reporting if diagnosis-only or `interlab-mcp` is unavailable).

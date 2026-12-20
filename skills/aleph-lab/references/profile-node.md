# Node.js & Next.js Performance Profiling Playbook (`aleph-lab` `profile` mode)

On-demand stack guide for `interlab:aleph-lab` `profile` mode. Runs **without** `interlab` MCP.

## Safety & Hygiene First

- **Copy / local build only:** Profile against a local production build and disposable/seeded data — **NEVER** attach profilers, load generators, or heap snapshots to live production instances.
- **Profiles and snapshots are secret:** `.cpuprofile`, `.heapprofile`, `.heapsnapshot`, Chrome traces, and HAR files capture environment variables, session cookies, JWTs, request bodies, and PII in memory. Direct **every** artifact (including `--diagnostic-dir`) into one untracked temp directory (`PROF_DIR="$(mktemp -d)"` once, then re-export that **same** literal path in any subsequent shell — do not call `mktemp -d` again or earlier captures will be missed by cleanup), delete it after summarizing metrics, and never commit, paste raw dumps into PRs, or upload to external trace viewers.
- **Exact workload + output-equality check:** Replay the exact same request corpus/inputs before and after and assert status + full response-body equality so a faster wrong response fails.

```bash
PROF_DIR="$(mktemp -d)"
```

## 1. Node.js CPU & Heap Profiling (`--cpu-prof`, `--heap-prof`, `0x`)

- **Built-in V8 CPU & sampling heap profilers (zero extra deps):**
  Node writes `.cpuprofile` / `.heapprofile` files **only on a clean exit** (`process.exit(0)`). Default `SIGTERM`/`SIGINT` termination of a long-running server produces **no profile file**. Follow this exact 4-step sequence for servers:
  1. Ensure the local server registers a clean-shutdown handler (e.g., `process.on('SIGINT', () => server.close(() => process.exit(0)))`) and start it with profiler output pointed to `${PROF_DIR:?}`:
     ```bash
     node --cpu-prof --cpu-prof-dir="${PROF_DIR:?}" dist/server.js &
     SERVER_PID=$!
     # For sampling allocation profiling (low overhead, no stop-the-world pause):
     # node --heap-prof --heap-prof-dir="${PROF_DIR:?}" dist/server.js &
     ```
  2. Drive the fixed workload against the local server.
  3. Trigger clean shutdown (`kill -INT "$SERVER_PID" && wait "$SERVER_PID"`) so the handler calls `process.exit(0)` and flushes the profile.
  4. Verify a non-empty profile exists before analyzing:
     ```bash
     ls -lh "${PROF_DIR:?}"/*.cpuprofile "${PROF_DIR:?}"/*.heapprofile 2>/dev/null
     ```
  Inspect `.cpuprofile` / `.heapprofile` locally (Chrome DevTools Performance/Memory tab or a local summary script extracting top self-time / allocation call frames).
- **Flamegraphs (`0x`):**
  ```bash
  npx 0x --output-dir "${PROF_DIR:?}/0x" -- node dist/server.js
  ```
  *(Note: `clinic` — `clinic doctor`/`flame`/`bubbleprof` — is no longer actively maintained and may be inaccurate on modern Node releases; prefer built-in `--cpu-prof`/`--heap-prof` or `0x`.)*
- **Heap leak isolation (disposable instance only):** Always pass `--diagnostic-dir="${PROF_DIR:?}"` alongside `--heapsnapshot-signal=SIGUSR2` so `Heap.*.heapsnapshot` never lands in the repository working directory:
  ```bash
  node --diagnostic-dir="${PROF_DIR:?}" --heapsnapshot-signal=SIGUSR2 dist/server.js
  ```
  Capture 2–3 snapshots across steady-state load (`kill -USR2 "$SERVER_PID"`) and compare objects allocated between snapshots 1 and 2 that remain retained in snapshot 3 (listeners, closures, unbounded `Map`/cache entries).

## 2. Event-Loop Lag & GC Stalls

When throughput drops or p99 spikes despite moderate average CPU:

```js
import { monitorEventLoopDelay } from 'node:perf_hooks';

// Resolution (ms) is included as a baseline floor in reported percentiles:
// an idle loop at resolution: 10 reads ~10 ms (and ~20 ms at resolution: 20).
const h = monitorEventLoopDelay({ resolution: 10 });
h.enable();
// After fixed workload:
console.log({
  el_p50_ms: h.percentile(50) / 1e6,
  el_p95_ms: h.percentile(95) / 1e6,
  el_p99_ms: h.percentile(99) / 1e6,
});
```

- Account for the `resolution` floor when interpreting readings (values below `resolution` are not plausible).
- Run with `node --trace-gc` (or a `PerformanceObserver` on `entryTypes: ['gc']`) to separate **GC stop-the-world pauses** (high short-lived allocation rate or heap limit thrashing) from **synchronous event-loop blocking** (`JSON.parse`/`stringify` on large payloads, sync `fs.*Sync`/`crypto`, catastrophic regex backtracking).

## 3. Next.js Bundle Analysis

Always analyze a **production build**, never `next dev`:

- **Next.js 16.4+ (Turbopack default):** `@next/bundle-analyzer` emits no report under Turbopack. Use the built-in analyzer:
  ```bash
  npx next analyze --output
  ```
- **Next.js 16.1–16.3:** Use the experimental analyzer command:
  ```bash
  npx next experimental-analyze --output
  ```
- **Next.js 16.0 (or explicit webpack builds on 16.x):** Configure `@next/bundle-analyzer` (gated by `ANALYZE=true`) and opt into webpack:
  ```bash
  ANALYZE=true npx next build --webpack
  ```
- **Next.js <= 15:** Webpack is already the default and `--webpack` is rejected as an unknown option. Configure `@next/bundle-analyzer` and run:
  ```bash
  ANALYZE=true npx next build
  ```
- Inspect client chunk sizes (and First Load JS build output on Next.js <= 15, where it is reported):
  - Heavy server-only libraries pulled across a `'use client'` boundary.
  - Barrel re-exports (`index.ts`) defeating tree-shaking.
  - Duplicate versions of large dependencies (date, chart, markdown, icon packs) or missing `next/dynamic` lazy imports for below-the-fold widgets.

## 4. RSC Waterfalls & Core Web Vitals on Local Production Build

Measure against a **local production server** (`npm run build && npm run start` on `http://127.0.0.1:3000` with a disposable DB):

- **RSC waterfall detection:**
  - Trace server render spans or instrument route `fetch`/DB timestamps to spot sequential `await` chains across `layout.tsx` → `page.tsx` → nested Server Components.
  - Look for missing `Promise.all(...)` parallelization, missing `<Suspense>` streaming boundaries around slow data, or uncached duplicate fetches missing `React.cache(...)`.
- **Local Core Web Vitals (LCP, CLS, TTFB, TBT / scripted INP):**
  - Run headless Lighthouse or Playwright + Chrome DevTools Protocol tracing locally against `http://127.0.0.1:3000` (fixed CPU/network throttling across 5+ runs, taking median/p95).
  - A load-only Lighthouse run has no user interactions and does **not** produce INP: use **TBT** (Total Blocking Time) as a load-time responsiveness proxy, or measure **INP** with scripted Playwright interactions (clicks/typing) during a Chrome trace.
  - Never compare a `next dev` run against a `next start` run.

## 5. Correctness Parity, Cleanup & Handoff to `aleph-lab`

Package the fixed workload into a repeatable script (e.g., `interlab.sh`) that:
1. Drives the exact same local endpoint/script workload with fixed concurrency and warmup.
2. Verifies HTTP status + full normalized response-body equality (or rendered DOM invariants) against the baseline (exit non-zero on mismatch).
3. Emits machine-readable metrics:
   ```bash
   METRIC latency_p95_ms=112.4
   METRIC event_loop_p99_ms=28.6
   METRIC heap_used_mb=94.2
   ```
4. Delete raw profiles and traces after extracting summary numbers:
   ```bash
   rm -rf "${PROF_DIR:?}"
   ```
5. Hand off the named bottleneck, baseline, and benchmark command to `aleph-lab`'s optimization loop (or stop after reporting if diagnosis-only or `interlab-mcp` is unavailable).

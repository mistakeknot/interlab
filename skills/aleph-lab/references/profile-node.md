# Node.js & Next.js Performance Profiling Playbook (`aleph-lab` `profile` mode)

On-demand stack guide for `interlab:aleph-lab` `profile` mode. Runs **without** `interlab` MCP.

## Safety & Hygiene First

- **Copy / local build only:** Profile against a local production build and disposable/seeded data — **NEVER** attach profilers, load generators, or heap snapshots to live production instances.
- **Profiles and snapshots are secret:** `.cpuprofile`, `.heapprofile`, `.heapsnapshot`, Chrome traces, and HAR files capture environment variables, session cookies, JWTs, request bodies, and PII in memory. Write them to an untracked temp directory (`mktemp -d`), delete after summarizing metrics, and never commit, paste raw dumps into PRs, or upload to external trace viewers.
- **Exact workload + output-equality check:** Replay the exact same request corpus/inputs before and after and assert status + response-body equality so a faster wrong response fails.

## 1. Node.js CPU & Heap Profiling (`--cpu-prof`, `--heap-prof`, `0x`, `clinic`)

- **Built-in V8 CPU & sampling heap profilers (zero extra deps):**
  ```bash
  PROF_DIR="$(mktemp -d)"
  node --cpu-prof --cpu-prof-dir="$PROF_DIR" dist/server.js
  # Sampling allocation profiler (low overhead, avoids stop-the-world snapshot pause):
  node --heap-prof --heap-prof-dir="$PROF_DIR" dist/server.js
  ```
  Inspect `.cpuprofile` / `.heapprofile` locally (e.g., Chrome DevTools Performance/Memory tab or local script summarizing top self-time / allocation call frames).
- **Flamegraphs & async bottleneck diagnosis (`0x` / `clinic`):**
  ```bash
  npx 0x --output-dir "$PROF_DIR/0x" -- node dist/server.js
  npx clinic doctor --dest "$PROF_DIR/clinic" -- node dist/server.js   # event-loop vs CPU vs I/O
  npx clinic flame  --dest "$PROF_DIR/clinic" -- node dist/server.js   # hot JS stacks
  npx clinic bubbleprof --dest "$PROF_DIR/clinic" -- node dist/server.js # async wait chains
  ```
- **Heap leak isolation (disposable instance only):** Capture 2–3 snapshots across steady-state load (`node --heapsnapshot-signal=SIGUSR2`) and compare objects allocated between snapshot 1 and 2 that remain retained in snapshot 3 (listeners, closures, unbounded `Map`/cache entries).

## 2. Event-Loop Lag & GC Stalls

When throughput drops or p99 spikes despite moderate average CPU:

```js
import { monitorEventLoopDelay, PerformanceObserver } from 'node:perf_hooks';

const h = monitorEventLoopDelay({ resolution: 20 });
h.enable();
// After fixed workload:
console.log({
  el_p50_ms: h.percentile(50) / 1e6,
  el_p95_ms: h.percentile(95) / 1e6,
  el_p99_ms: h.percentile(99) / 1e6,
});
```

- Run with `node --trace-gc` (or observe `entryTypes: ['gc']`) to separate **GC stop-the-world pauses** (high short-lived allocation rate or heap limit thrashing) from **synchronous event-loop blocking** (`JSON.parse`/`stringify` on large payloads, sync `fs.*Sync`/`crypto`, catastrophic regex backtracking).

## 3. Next.js Bundle Analysis

Always analyze a **production build**, never `next dev`:

1. Configure `@next/bundle-analyzer` (enabled when `ANALYZE=true`) and run:
   ```bash
   ANALYZE=true npm run build
   ```
2. Inspect client chunk sizes and First Load JS:
   - Heavy server-only libraries pulled across a `'use client'` boundary.
   - Barrel re-exports (`index.ts`) defeating tree-shaking.
   - Duplicate versions of large dependencies (date, chart, markdown, icon packs) or missing `next/dynamic` lazy imports for below-the-fold widgets.

## 4. RSC Waterfalls & Core Web Vitals on Local Production Build

Measure against a **local production server** (`npm run build && npm run start` on `http://127.0.0.1:3000` with a disposable DB):

- **RSC waterfall detection:**
  - Trace server render spans or instrument route `fetch`/DB timestamps to spot sequential `await` chains across `layout.tsx` → `page.tsx` → nested Server Components.
  - Look for missing `Promise.all(...)` parallelization, missing `<Suspense>` streaming boundaries around slow data, or uncached duplicate fetches missing `React.cache(...)`.
- **Local Core Web Vitals (LCP, INP, CLS, TTFB):**
  - Run headless Lighthouse or Playwright + Chrome DevTools Protocol tracing locally against `http://127.0.0.1:3000` (with fixed CPU/network throttling across runs, e.g., 5+ iterations, taking median/p95).
  - Never compare a `next dev` run against a `next start` run.

## 5. Correctness Parity & Handoff to `aleph-lab`

Package the fixed workload into a repeatable script (e.g., `interlab.sh`) that:
1. Drives the exact same local endpoint/script workload with fixed concurrency and warmup.
2. Verifies HTTP status + normalized response-body equality (or rendered DOM invariants) against the baseline (exit non-zero on mismatch).
3. Emits machine-readable metrics:
   ```bash
   METRIC latency_p95_ms=112.4
   METRIC event_loop_p99_ms=18.6
   METRIC heap_used_mb=94.2
   ```
4. Delete `$PROF_DIR` raw profiles after recording summary numbers, then hand off the named bottleneck, baseline, and benchmark command to `aleph-lab`'s optimization loop.

---
name: aleph-lab
description: Measurement-first profiling (profile mode, no MCP — use when something is slow and you do not know why) and autonomous experiment / --multi loop via interlab MCP with mutation provenance; supersedes autoresearch and autoresearch-multi.
---

# Aleph Lab — Profile, Experiment & Campaign Loop

Measure first (`profile` mode), then optimize metrics (latency, binary size, test speed, throughput, memory) via isolated benchmark loops with JSONL logs, git checkpoints, and SQLite mutation provenance.

## Mode Selection & Boundaries

- **`profile` mode (front door — exempt from MCP gate):** Use when something is slow or memory-heavy and the bottleneck (or bad commit) is unknown. Runs **before** and is **explicitly exempt from** the `interlab` MCP check — works natively even when `interlab-mcp` is unavailable.
- **Experiment / `--multi` loop (requires `interlab` MCP):** Use once you have a repeatable benchmark command and primary metric.
- **Not for:** Regressions with a known bad commit → `clavain:aleph-debug`; reviewing a diff for speed → `interflux:fd-performance`.

## Profile Mode (No MCP Required)

1. **Output & handoff:** Produce **one named bottleneck**, a **measured baseline** (p50/p95/p99 or RSS/allocs), and a **repeatable benchmark command** emitting `METRIC <name>=<value>`. Hand off to the optimization loop below, or **stop after reporting** if the user asked only for diagnosis or `interlab-mcp` is unavailable.
2. **Safety guardrails (mandatory):**
   - **Copy-only:** Profile a copy or disposable instance only — **NEVER** live production.
   - **DB safety:** Plain `EXPLAIN` only on live DBs (`EXPLAIN ANALYZE` executes writes). Run `EXPLAIN (ANALYZE, BUFFERS)` on a disposable copy only.
   - **Secret hygiene:** Treat heap snapshots, core dumps, flamegraphs, and SQL traces as **secret** (memory/traces hold credentials/PII) — never commit, paste raw dumps in PRs, or upload externally.
   - **Correctness parity:** Run the exact same workload before and after plus an **output-equality check** so a faster wrong answer fails.
3. **On-demand stack playbooks (load only the matching stack):**
   - Rust (`flamegraph`/`perf`/`samply`, `dhat`/`heaptrack`, `criterion`): [references/profile-rust.md](references/profile-rust.md)
   - SQL (Postgres/SQLite plans, Prisma/Drizzle N+1, index selectivity): [references/profile-sql.md](references/profile-sql.md)
   - Node / Next.js (`--cpu-prof`/`--heap-prof`, `0x`, event-loop, bundle/RSC/CWV): [references/profile-node.md](references/profile-node.md)

## Loop Prerequisites (Iterative Loop & `--multi` Only)

*`profile` mode is exempt.* Before editing files in the loop, confirm `interlab` MCP tools are loaded (else stop and inform the user):
- **Single-campaign:** `init_experiment`, `run_experiment`, `log_experiment`
- **Provenance:** `mutation_record`, `mutation_query`, `mutation_genealogy`
- **Multi-campaign (`--multi`):** `plan_campaigns`, `dispatch_campaigns`, `status_campaigns`, `synthesize_campaigns`

## Resume an Active Campaign FIRST (CRITICAL)

Check for an active campaign (`hooks/detect-campaign.sh`, existing `interlab.md`, or active campaign beads) before setup:
- **Single-campaign resume:** Read `interlab.md` and `mutation_query`/logs, then jump to **Step 3 (Iterate)**. **Do NOT call `init_experiment` again** and do not re-run the baseline (resets counters and clears file scope).
- **Multi-campaign resume (`--multi`):** Call `status_campaigns` for `parent_bead_id` (skip `plan_campaigns`); re-spawn stopped campaigns, and run `dispatch_campaigns` to succeed first for previously refused work.

## Single-Campaign Workflow (Fresh Campaign Only)

1. **Setup:** Create `interlab.md` (metric, `lower_is_better`/`higher_is_better`, file scope, invariants, ideas, results) and a `METRIC <name>=<value>` script (`interlab.sh` or `${CLAUDE_PLUGIN_ROOT}/scripts/`). Archive `interlab.md` on retirement.
2. **Init & Baseline:** Call `init_experiment` (`record_only`, `baseline_metric` optional). Run `run_experiment` once on unmodified code and log via `log_experiment`.
3. **Iterate:**
   - Form one falsifiable hypothesis (check `mutation_query`/`mutation_genealogy` first).
   - Apply one focused edit in scope. **Do NOT run manual `git` commands** (`commit`/`checkout`/`reset`) — `log_experiment` handles git when scope is set (empty scope skips auto-commit/revert).
   - Run `run_experiment` (with output-equality/correctness checks), then `log_experiment` + `mutation_record`:
     - **Standard:** `'keep'` (improved + checks pass), `'discard'` (regressed/neutral, OR secondary metric degraded **>20%**), `'crash'` (build/test failure or invalid metric).
     - **Record-only (`record_only: true`):** ONLY `'record'` or `'crash'`.
     - **Missing/non-finite metric:** Server blocks `'keep'`/`'record'` on missing/`NaN`/`Inf` but allows `'discard'` (logs false `0`). You **MUST log `'crash'`** — never `'discard'`.
4. **Stop:** Halt at target or circuit breakers (**50 max runs**, **3 consecutive crashes**, **10 runs without improvement**). Report baseline vs best, kept commits, rejected ideas, and verification.

## Multi-Campaign Workflow (`--multi`)

1. **Decompose:** 2–5 disjoint campaigns (non-overlapping scopes or worktrees).
2. **Plan (`plan_campaigns`):** Pass `plan_json` to create campaign beads + scopes under `parent_bead_id` (requires `bd`).
3. **Claim & Spawn (`dispatch_campaigns`):** **`dispatch_campaigns` only claims beads and returns ready campaigns; it does NOT launch agents**. Refused claims return `claim_failed` + `bd` error (not dispatched). Spawn **one parallel subagent per ready campaign** in its `working_directory`, instructing children to iterate directly and **NOT call `init_experiment`** (erases planned scope).
4. **Monitor & Synthesize:** `status_campaigns` → `synthesize_campaigns`.

## Hard Invariants & Legacy

Never weaken tests, skip correctness checks, or run manual `git` commands inside a loop; always call `run_experiment` immediately before `log_experiment`. Supersedes `interlab:autoresearch` and `interlab:autoresearch-multi`.

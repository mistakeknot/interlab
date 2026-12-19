---
name: aleph-lab
description: Autonomous experiment & multi-campaign optimization loop via interlab MCP — resume or run single-metric edit/benchmark/keep-or-discard cycles and parallel --multi campaign orchestration with mutation provenance; supersedes autoresearch and autoresearch-multi.
---

# Aleph Lab — Autonomous Experiment & Campaign Loop

Systematically optimize measurable engineering metrics (latency, binary size, test speed, throughput, memory) using isolated benchmark loops with JSONL persistence, git checkpoints, and SQLite mutation provenance.

## Prerequisites (Verify Before Starting)

Confirm the `interlab` MCP server tools are loaded before editing any files (if absent, stop and inform the user):
- **Single-campaign loop:** `init_experiment`, `run_experiment`, `log_experiment`
- **Mutation provenance:** `mutation_record`, `mutation_query`, `mutation_genealogy`
- **Multi-campaign orchestration (`--multi`):** `plan_campaigns`, `dispatch_campaigns`, `status_campaigns`, `synthesize_campaigns`

## Resume an Active Campaign FIRST (CRITICAL)

Before starting a new setup, check whether a campaign is already active (e.g., triggered by `hooks/detect-campaign.sh`, an existing `interlab.md`, or active campaign beads):
- **Single-campaign resume:** Read `interlab.md` and prior `mutation_query` / run logs, then jump directly to **Step 3 (Iterate)**. **Do NOT call `init_experiment` again and do NOT re-run the baseline** — calling `init_experiment` a second time resets run/crash counters and clears the configured file scope.
- **Multi-campaign resume (`--multi`):** Call `status_campaigns` for the existing `parent_bead_id`. **Do NOT re-run `plan_campaigns`**; re-dispatch and spawn subagents only for incomplete campaigns whose agents stopped.

## Single-Campaign Workflow (Fresh Campaign Only)

1. **Setup (`interlab.md` & benchmark script):** Define the primary metric name, direction (`lower_is_better` or `higher_is_better`), file scope, invariants (tests that must stay green), and a reproducible benchmark emitting `METRIC <name>=<value>` lines (`interlab.sh` or `${CLAUDE_PLUGIN_ROOT}/scripts/`). Maintain `interlab.md` as the living document (goal, constraints, ideas backlog, results summary) and archive it when retiring the campaign.
2. **Initialize & Baseline:** Call `init_experiment` (key optional parameters: `record_only` for observation-only loops, `baseline_metric` if seeded). Run `run_experiment` once on the unmodified baseline and record it via `log_experiment`.
3. **Iterate:**
   - Form one falsifiable hypothesis (check `mutation_query` / `mutation_genealogy` to avoid repeating dead ends).
   - Apply one focused code change within authorized scope. **Do NOT run manual `git` commands (`git commit`/`git checkout`/`git reset`)** — `log_experiment` manages git state. *(Note: a bare `init_experiment` without file scope leaves scope empty, so `log_experiment` will skip auto-commit/revert until file scope is configured.)*
   - Run `run_experiment` and inspect primary + secondary metrics and correctness checks.
   - Call `log_experiment` (and `mutation_record` for lineage):
     - **Standard campaign decisions:** `'keep'` (improved + checks pass), `'discard'` (regressed/neutral, OR **any secondary metric degraded by >20%**), or `'crash'` (build/test failure or invalid metric).
     - **Record-only campaigns (`record_only: true`):** accept ONLY `'record'` or `'crash'`.
     - **Non-finite / missing primary metric rule:** The server rejects `'keep'` and `'record'` when the primary metric is missing, `NaN`, or `Inf`, but does **not** block `'discard'` (which records a false `0`). You **MUST log `'crash'`** on missing or non-finite metrics — never `'discard'`.
4. **Circuit-Breaker Limits & Stop:** Stop at target threshold or circuit-breaker limits (**50 max runs**, **3 consecutive crashes**, **10 runs without improvement**). Report baseline vs best metric, kept commits, rejected hypotheses, and verification status.

## Multi-Campaign Workflow (`--multi`)

1. **Decompose:** Design 2–5 disjoint optimization campaigns (non-overlapping file scopes or isolated worktrees).
2. **Plan (`plan_campaigns`):** Pass validated `plan_json` to create tracked campaign beads + file scopes under `parent_bead_id` (requires `bd` CLI).
3. **Claim & Spawn (`dispatch_campaigns` + subagents):** Call `dispatch_campaigns` for `parent_bead_id` — note that **`dispatch_campaigns` only claims the beads and returns the ready campaign list; it does NOT launch agents**. The orchestrator MUST then spawn **one parallel subagent per ready campaign**, instructing each child to run the loop directly and **NOT call `init_experiment`** (which would erase the file scope written by `plan_campaigns`).
4. **Monitor & Synthesize:** Track progress via `status_campaigns` and merge/compare outcomes via `synthesize_campaigns`.

## Hard Invariants

- Never weaken tests, skip correctness checks, or run manual `git` commands inside a managed loop.
- Always call `run_experiment` immediately before `log_experiment`.

## Legacy Compatibility

Supersedes `interlab:autoresearch` and `interlab:autoresearch-multi`.

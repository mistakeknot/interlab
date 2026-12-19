---
name: aleph-lab
description: Autonomous experiment & multi-campaign optimization loop via interlab MCP — single-metric edit/benchmark/keep-or-discard cycles and parallel --multi campaign orchestration with mutation provenance; supersedes autoresearch and autoresearch-multi.
---

# Aleph Lab — Autonomous Experiment & Campaign Loop

Systematically optimize measurable engineering metrics (latency, binary size, test speed, throughput, memory) using isolated benchmark loops with JSONL persistence, git checkpoints, and SQLite mutation provenance.

## Prerequisites (Verify Before Starting)

Confirm the `interlab` MCP server tools are loaded before editing any files (if absent, stop and inform the user):
- **Single-campaign loop:** `init_experiment`, `run_experiment`, `log_experiment`
- **Mutation provenance:** `mutation_record`, `mutation_query`, `mutation_genealogy`
- **Multi-campaign orchestration (`--multi`):** `plan_campaigns`, `dispatch_campaigns`, `status_campaigns`, `synthesize_campaigns`

## Mode Selection

- **Single mode (default):** Optimizing one primary metric on one scoped subsystem (`init_experiment` → `run_experiment` → `log_experiment` loop).
- **Multi-campaign mode (`--multi`):** Broad optimization spanning multiple metrics, subsystems, or competing approaches in parallel (`plan_campaigns` → `dispatch_campaigns` → `status_campaigns` → `synthesize_campaigns`).

## Single-Campaign Workflow

1. **Setup (`interlab.md` & benchmark script):** Define the primary metric name, direction (`lower_is_better` or `higher_is_better`), scope of editable files, invariants (tests/contracts that must remain green), and a reproducible benchmark command emitting `METRIC <name>=<value>` lines (e.g., `interlab.sh` or scripts in `${CLAUDE_PLUGIN_ROOT}/scripts/`).
2. **Initialize & Baseline:** Call `init_experiment` with metric name, direction, benchmark command, and mode (standard keep/discard or **record-only**). Run `run_experiment` once on the unmodified baseline and record it via `log_experiment`.
3. **Iterate:**
   - Form a concrete, falsifiable hypothesis (check `mutation_query` / `mutation_genealogy` to avoid repeating dead ends).
   - Apply one focused code change within authorized scope.
   - Run `run_experiment` and inspect both the primary metric and safety/test checks.
   - Call `log_experiment` (and `mutation_record` for hypothesis/lineage tracking):
     - **Standard campaign decisions:** `'keep'` (improved + checks pass), `'discard'` (regressed/neutral), or `'crash'` (build/test failure or non-finite/missing metric).
     - **Record-only campaign decisions:** ONLY `'record'` or `'crash'` (rejected if `'keep'`/`'discard'` is passed).
     - **Non-finite / missing primary metric gate:** If the primary metric is missing, `NaN`, or `Inf`, the MCP server rejects `'keep'`/`'discard'`/`'record'` — you MUST log it as `'crash'`.
4. **Stop & Summarize:** Stop at budget, plateau, or target threshold. Report baseline vs best metric, total runs, kept commits, key rejected hypotheses, and verification status.

## Multi-Campaign Workflow (`--multi`)

1. **Decompose:** Inspect the repository and design 2–5 disjoint optimization campaigns (non-overlapping file scopes or isolated worktrees) with explicit metrics, directions, and constraints.
2. **Plan (`plan_campaigns`):** Pass validated `plan_json` to create tracked campaign beads under a `parent_bead_id` (requires `bd` CLI).
3. **Dispatch (`dispatch_campaigns`):** Launch parallel subagent loops for the planned `parent_bead_id`; each child executes the Single-Campaign Workflow above.
4. **Monitor & Synthesize:** Track progress via `status_campaigns` and merge/compare cross-campaign outcomes via `synthesize_campaigns` (calling out metric tradeoffs, regressions, and winning mutations).

## Hard Invariants

- Never weaken tests, skip correctness checks, or cherry-pick noisy single-sample wins.
- Always call `run_experiment` immediately before `log_experiment` (the server rejects orphaned logs).
- Keep every experimental edit reversible and within declared file scope.

## Legacy Compatibility

Supersedes `interlab:autoresearch` and `interlab:autoresearch-multi`.

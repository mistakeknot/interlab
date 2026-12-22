---
name: aleph-lab
description: Profile mode (no MCP — when something is slow and you do not know why) and experiment / --multi loop via interlab MCP; supersedes autoresearch and autoresearch-multi.
---

# Aleph Lab (Compact)

- **Profile mode (BEFORE & exempt from MCP gate):** Slow/memory-heavy with unknown bottleneck or commit (works without `interlab-mcp`). Output: 1 named bottleneck, baseline (p50/p95/p99 or RSS/allocs), and `METRIC <name>=<value>` command → hand off to loop (or stop if diagnosis-only/no MCP). Load `references/profile-{rust,sql,node}.md` on demand. Not for known-commit regressions (`clavain:aleph-debug`) or diff review (`interflux:fd-performance`).
  - **Safety:** Copy/disposable only (never live prod); plain `EXPLAIN` only on live DBs (`EXPLAIN (ANALYZE, BUFFERS)` on copies); treat dumps/flamegraphs/traces as secret (never commit/paste/upload); same workload + output-equality check.
- **Loop MCP gate (loop & `--multi` only):** `{init,run,log}_experiment`, `mutation_{record,query,genealogy}`, (`--multi`) `{plan,dispatch,status,synthesize}_campaigns`.

1. **Resume first:** Active (`interlab.md`/`detect-campaign.sh`) → **do NOT call `init_experiment`** or re-baseline. `--multi`: `status_campaigns`; re-spawn stopped only; refused work needs `dispatch_campaigns` first.
2. **Single:** `interlab.md` + benchmark → `init_experiment` (`record_only`, `baseline_metric`) → baseline → edit → `run_experiment` → `log_experiment`.
   - **No manual `git` commands**; discard if secondary degrades **>20%**.
   - **Non-finite/missing:** **MUST log `crash`** (never `discard`). **Record-only:** `record`|`crash`.
   - **Breakers:** 50 runs, 3 consecutive crashes, 10 no-improvement.
3. **Multi:** `plan_campaigns` (`plan_json`, `bd`) → `dispatch_campaigns` (claims; `claim_failed` blocked) → **spawn one parallel subagent** per ready campaign in `working_directory` (no `init_experiment`) → `status_campaigns` → `synthesize_campaigns`.

Supersedes `autoresearch` and `autoresearch-multi`.

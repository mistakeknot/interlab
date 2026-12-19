---
name: aleph-lab
description: Autonomous experiment & --multi campaign optimization loop via interlab MCP; supersedes autoresearch and autoresearch-multi.
---

# Aleph Lab (Compact)

Verify `interlab` MCP tools first: `{init,run,log}_experiment`, `mutation_{record,query,genealogy}`, and (`--multi`) `{plan,dispatch,status,synthesize}_campaigns`.

1. **Resume first (CRITICAL):** If a campaign is already active (`interlab.md` / `detect-campaign.sh`), **do NOT call `init_experiment` or re-run the baseline** (wipes scope and run/crash counts) — resume iterating directly. For `--multi`, check `status_campaigns` and re-spawn only stopped campaigns without re-planning.
2. **Single mode:** Setup `interlab.md` + `METRIC <name>=<value>` benchmark → `init_experiment` (`record_only`, `baseline_metric`) → baseline → iterate: edit → `run_experiment` → `log_experiment`.
   - **No manual `git` commands** (`log_experiment` handles git when scope is set).
   - Discard if a secondary metric degrades **>20%**.
   - **Non-finite/missing metric:** Server blocks `keep`/`record` but NOT `discard` — you **MUST log `crash`** (never `discard`).
   - **Record-only:** `record` | `crash` only.
   - **Circuit breakers:** 50 runs, 3 consecutive crashes, 10 runs without improvement.
3. **Multi mode (`--multi`):** `plan_campaigns` (`plan_json`, requires `bd`) → `dispatch_campaigns` (claims beads only) → **spawn one parallel subagent per ready campaign** (tell children NOT to call `init_experiment`) → `status_campaigns` → `synthesize_campaigns`.

Supersedes `autoresearch` and `autoresearch-multi`.

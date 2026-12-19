---
name: aleph-lab
description: Autonomous experiment & --multi campaign optimization loop via interlab MCP; supersedes autoresearch and autoresearch-multi.
---

# Aleph Lab (Compact)

Verify `interlab` MCP tools are present before starting: `init_experiment`, `run_experiment`, `log_experiment`, `mutation_{record,query,genealogy}`, and (for `--multi`) `{plan,dispatch,status,synthesize}_campaigns`.

1. **Single mode (default):** Define metric, direction (`lower_is_better`|`higher_is_better`), scope, invariants, and `METRIC <name>=<value>` benchmark → `init_experiment` → baseline `run_experiment` + `log_experiment` → iterate hypothesis → edit → `run_experiment` → `log_experiment`.
   - Standard decisions: `keep` | `discard` | `crash`.
   - Record-only campaigns accept ONLY `record` | `crash`.
   - Missing or non-finite (`NaN`/`Inf`) primary metric MUST be logged as `crash`.
2. **Multi mode (`--multi`):** Decompose disjoint campaigns → `plan_campaigns` (`plan_json`, requires `bd`) → `dispatch_campaigns` (`parent_bead_id`) → `status_campaigns` → `synthesize_campaigns`.

Never weaken tests or log without a preceding `run_experiment`. Supersedes `autoresearch` and `autoresearch-multi`.

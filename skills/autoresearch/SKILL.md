---
name: autoresearch
description: Deprecated compatibility shim redirecting to interlab:aleph-lab (single-campaign mode).
---

# Autoresearch (Compatibility Shim)

> **Deprecated:** `interlab:autoresearch` has been consolidated into **`interlab:aleph-lab`** (single-campaign mode). Load and follow `interlab:aleph-lab` instead.

## Canonical Target

- **Primary skill:** `interlab:aleph-lab`

## Minimal Inline Fallback

Verify `init_experiment`, `run_experiment`, and `log_experiment` MCP tools exist; run a baseline before editing; iterate one hypothesis at a time; log missing/non-finite primary metrics as `'crash'` (and use `'record'`|`'crash'` only in record-only campaigns).

"""Structural and contract tests for interlab:aleph-lab and legacy shims."""

from pathlib import Path
import json
import re

ROOT = Path(__file__).resolve().parent.parent.parent
SKILLS_DIR = ROOT / "skills"
AL_DIR = SKILLS_DIR / "aleph-lab"
REFS_DIR = AL_DIR / "references"

STACK_REFS = {
    "profile-rust.md": (
        "cargo flamegraph",
        "perf record",
        "samply",
        "dhat",
        "heaptrack",
        "criterion",
        "debug = true",
    ),
    "profile-sql.md": (
        "EXPLAIN (ANALYZE, BUFFERS)",
        "EXPLAIN QUERY PLAN",
        "Prisma",
        "Drizzle",
        "N+1",
        "selectivity",
    ),
    "profile-node.md": (
        "--cpu-prof",
        "--heap-prof",
        "0x",
        "clinic",
        "monitorEventLoopDelay",
        "bundle-analyzer",
        "RSC",
        "Core Web Vitals",
    ),
}


def test_aleph_lab_and_shims_contract():
    plugin = json.loads((ROOT / ".claude-plugin" / "plugin.json").read_text(encoding="utf-8"))
    assert "./skills/aleph-lab" in plugin["skills"]
    full = (AL_DIR / "SKILL.md").read_text(encoding="utf-8")
    compact = (AL_DIR / "SKILL-compact.md").read_text(encoding="utf-8")
    assert len(full.encode("utf-8")) <= 6144, f"SKILL.md exceeds 6 KB ({len(full.encode('utf-8'))} B)"
    assert len(compact.encode("utf-8")) <= 2048, f"SKILL-compact.md exceeds 2 KB ({len(compact.encode('utf-8'))} B)"
    for tool in (
        "init_experiment",
        "run_experiment",
        "log_experiment",
        "mutation_record",
        "mutation_query",
        "mutation_genealogy",
        "plan_campaigns",
        "dispatch_campaigns",
        "status_campaigns",
        "synthesize_campaigns",
    ):
        assert tool in full, f"aleph-lab missing MCP tool {tool}"
    for req in (
        "Do NOT call `init_experiment` again",
        "Do NOT run manual `git` commands",
        ">20%",
        "50 max runs",
        "3 consecutive crashes",
        "10 runs without improvement",
        "record_only",
        "baseline_metric",
        "does NOT launch agents",
        "working_directory",
        "MUST log `'crash'`",
    ):
        assert req in full, f"aleph-lab/SKILL.md missing required contract {req!r}"
    for req in (
        "do NOT call `init_experiment`",
        "No manual `git` commands",
        "MUST log `crash`",
        "spawn one parallel subagent",
        "working_directory",
    ):
        assert req in compact, f"aleph-lab/SKILL-compact.md missing {req!r}"
    for text in (full, compact):
        assert not re.search(r"/(?:home|Users|root)/[A-Za-z0-9._-]+/", text)
    for shim in ("autoresearch", "autoresearch-multi"):
        stext = (SKILLS_DIR / shim / "SKILL.md").read_text(encoding="utf-8")
        assert len(stext.encode("utf-8")) <= 2048
        assert "interlab:aleph-lab" in stext
        assert "deprecated" in stext.lower()


def test_aleph_lab_profile_mode_and_guardrails():
    full = (AL_DIR / "SKILL.md").read_text(encoding="utf-8")
    compact = (AL_DIR / "SKILL-compact.md").read_text(encoding="utf-8")

    # Profile mode documented in both full and compact, and placed BEFORE MCP gate
    assert "## Profile Mode" in full
    assert "## Loop Prerequisites" in full
    assert full.index("## Profile Mode") < full.index("## Loop Prerequisites"), (
        "Profile Mode must appear before Loop Prerequisites (MCP gate)"
    )

    for label, text in (("SKILL.md", full), ("SKILL-compact.md", compact)):
        lower = text.lower()
        assert "profile" in lower, f"{label} missing profile mode"
        assert "exempt" in lower and "interlab-mcp" in text, (
            f"{label} must explicitly exempt profile mode from the interlab MCP gate"
        )
        assert "clavain:aleph-debug" in text, f"{label} missing known-commit regression boundary"
        assert "interflux:fd-performance" in text, f"{label} missing diff speed review boundary"
        # Lens 3 safety guardrails: copy-only, plain EXPLAIN on live, secret dumps, output-equality
        assert "never" in lower and "live" in lower and "copy" in lower, (
            f"{label} missing copy-only / never-live-production guardrail"
        )
        assert "Plain `EXPLAIN`" in text or "plain `EXPLAIN`" in text, (
            f"{label} missing plain EXPLAIN guardrail for live DBs"
        )
        assert "EXPLAIN (ANALYZE, BUFFERS)" in text, (
            f"{label} missing EXPLAIN (ANALYZE, BUFFERS) copy-only guidance"
        )
        assert "secret" in lower and "flamegraph" in lower, (
            f"{label} missing secret-hygiene guardrail for dumps/flamegraphs/traces"
        )
        assert "output-equality" in lower, (
            f"{label} missing output-equality correctness parity guardrail"
        )


def test_aleph_lab_profile_stack_references():
    full = (AL_DIR / "SKILL.md").read_text(encoding="utf-8")
    for filename, keywords in STACK_REFS.items():
        rel_link = f"references/{filename}"
        assert rel_link in full, f"SKILL.md missing link to {rel_link}"
        ref_path = REFS_DIR / filename
        assert ref_path.is_file(), f"Missing stack reference {ref_path}"
        content = ref_path.read_text(encoding="utf-8")
        assert len(content.encode("utf-8")) > 500, f"{filename} is unexpectedly short"
        for kw in keywords:
            assert kw in content, f"{filename} missing expected stack coverage {kw!r}"
        # Public path hygiene check
        assert not re.search(r"/(?:home|Users|root)/[A-Za-z0-9._-]+/", content)

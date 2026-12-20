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
        'PROF_DIR="$(mktemp -d)"',
        "${PROF_DIR:?}",
        'rm -rf "${PROF_DIR:?}"',
        "cargo flamegraph",
        "--manifest-path",
        "perf record",
        "--call-graph fp",
        "samply",
        "dhat",
        "Profiler::builder()",
        ".file_name(",
        "heaptrack",
        "criterion",
        "std::hint::black_box",
        "debug = true",
    ),
    "profile-sql.md": (
        'PROF_DIR="$(mktemp -d)"',
        "${PROF_DIR:?}",
        'rm -rf "${PROF_DIR:?}"',
        "EXPLAIN (ANALYZE, BUFFERS)",
        "EXPLAIN QUERY PLAN",
        ".stats on",
        "Fullscan Steps",
        ".backup",
        "VACUUM INTO",
        "ORDER BY",
        "public plan visualizers",
        "Prisma",
        "Drizzle",
        "N+1",
        "selectivity",
    ),
    "profile-node.md": (
        'PROF_DIR="$(mktemp -d)"',
        "${PROF_DIR:?}",
        'rm -rf "${PROF_DIR:?}"',
        "--cpu-prof",
        "--heap-prof",
        '--diagnostic-dir="${PROF_DIR:?}"',
        "--heapsnapshot-signal=SIGUSR2",
        "process.exit(0)",
        "0x",
        "monitorEventLoopDelay",
        "next analyze --output",
        "next build --webpack",
        "bundle-analyzer",
        "RSC",
        "Core Web Vitals",
        "TBT",
    ),
}

FORBIDDEN_REF_PATTERNS = {
    "profile-rust.md": (
        "criterion::black_box",
    ),
    "profile-sql.md": (
        "count + sample",
        "staging clone",
        ".scanstats",
    ),
    "profile-node.md": (
        "import { monitorEventLoopDelay, PerformanceObserver }",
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


def _extract_frontmatter(text: str) -> str:
    match = re.match(r"^---\n(.*?)\n---", text, re.DOTALL)
    assert match, "Missing YAML frontmatter"
    return match.group(1)


def test_aleph_lab_profile_mode_and_guardrails():
    full = (AL_DIR / "SKILL.md").read_text(encoding="utf-8")
    compact = (AL_DIR / "SKILL-compact.md").read_text(encoding="utf-8")

    # User-style trigger phrase in frontmatter description of both files
    for label, text in (("SKILL.md", full), ("SKILL-compact.md", compact)):
        fm = _extract_frontmatter(text)
        assert "when something is slow and you do not know why" in fm.lower(), (
            f"{label} frontmatter missing user-style slow/unknown trigger"
        )

    # Profile mode placed BEFORE MCP gate in BOTH full and compact
    assert "## Profile Mode" in full and "## Loop Prerequisites" in full
    assert full.index("## Profile Mode") < full.index("## Loop Prerequisites"), (
        "SKILL.md: Profile Mode must appear before Loop Prerequisites (MCP gate)"
    )
    assert "**Profile mode" in compact and "**Loop MCP gate" in compact
    assert compact.index("**Profile mode") < compact.index("**Loop MCP gate"), (
        "SKILL-compact.md: Profile mode must appear before Loop MCP gate"
    )

    # Full-clause guardrail & routing assertions on SKILL.md (meaning-preserving)
    for clause in (
        "explicitly exempt from** the `interlab` MCP check",
        "interlab-mcp` is unavailable",
        "stop after reporting",
        "clavain:aleph-debug",
        "interflux:fd-performance",
        "Profile a copy or disposable instance only — **NEVER** live production.",
        "Plain `EXPLAIN` only on live DBs (`EXPLAIN ANALYZE` executes writes).",
        "Run `EXPLAIN (ANALYZE, BUFFERS)` on a disposable copy only.",
        "never commit, paste raw dumps in PRs, or upload externally.",
        "exact same workload before and after plus an **output-equality check**",
    ):
        assert clause in full, f"SKILL.md missing required guardrail/routing clause {clause!r}"

    # Full-clause guardrail & routing assertions on SKILL-compact.md (meaning-preserving)
    for clause in (
        "Profile mode (BEFORE & exempt from MCP gate)",
        "works without `interlab-mcp`",
        "stop if diagnosis-only/no MCP",
        "clavain:aleph-debug",
        "interflux:fd-performance",
        "Copy/disposable only (never live prod)",
        "plain `EXPLAIN` only on live DBs (`EXPLAIN (ANALYZE, BUFFERS)` on copies)",
        "treat dumps/flamegraphs/traces as secret (never commit/paste/upload)",
        "same workload + output-equality check",
    ):
        assert clause in compact, f"SKILL-compact.md missing required guardrail/routing clause {clause!r}"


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
        for forbidden in FORBIDDEN_REF_PATTERNS.get(filename, ()):
            assert forbidden not in content, f"{filename} still contains forbidden pattern {forbidden!r}"
        # Public path hygiene check
        assert not re.search(r"/(?:home|Users|root)/[A-Za-z0-9._-]+/", content)

"""Structural and contract tests for interlab:aleph-lab and legacy shims."""

from pathlib import Path
import json
import re

ROOT = Path(__file__).resolve().parent.parent.parent
SKILLS_DIR = ROOT / "skills"


def test_aleph_lab_and_shims_contract():
    plugin = json.loads((ROOT / ".claude-plugin" / "plugin.json").read_text(encoding="utf-8"))
    assert "./skills/aleph-lab" in plugin["skills"]
    al = SKILLS_DIR / "aleph-lab"
    full = (al / "SKILL.md").read_text(encoding="utf-8")
    compact = (al / "SKILL-compact.md").read_text(encoding="utf-8")
    assert len(full.encode("utf-8")) <= 7168
    assert len(compact.encode("utf-8")) <= 2048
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
    assert "record-only" in full.lower()
    assert "non-finite" in full.lower()
    for text in (full, compact):
        assert not re.search(r"/(?:home|Users|root)/[A-Za-z0-9._-]+/", text)
    for shim in ("autoresearch", "autoresearch-multi"):
        stext = (SKILLS_DIR / shim / "SKILL.md").read_text(encoding="utf-8")
        assert len(stext.encode("utf-8")) <= 2048
        assert "interlab:aleph-lab" in stext
        assert "deprecated" in stext.lower()

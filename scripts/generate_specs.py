"""Generate RFC 2119 runnable specifications from Go test output.

Runs `go test -json` for one or more specable Go packages, keeps ONLY tests
whose names contain RFC 2119 keywords (MUST, MUST NOT, SHOULD, SHOULD NOT,
MAY, REQUIRED, SHALL, OPTIONAL, RECOMMENDED), and emits one markdown spec per
specable surface in natural specification order (defaulting to code order).

Usage:
    python3 scripts/generate_specs.py --pkg ./semiring
    python3 scripts/generate_specs.py --pkg ./reducer --out-dir docs/specs
    python3 scripts/generate_specs.py --all --out-dir docs/specs
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

_RFC2119_RE = re.compile(
    r"\b(MUST NOT|MUST|SHALL NOT|SHALL|SHOULD NOT|SHOULD|REQUIRED|RECOMMENDED|MAY|OPTIONAL)\b"
)

_DEFAULT_PACKAGES = (
    "./graph",
    "./semiring",
    "./reducer",
    "./measurement",
    "./streaming",
    "./adapter",
    "./adapter/otel",
    "./detector",
)

# Preferred natural ordering of specable surfaces per package.
# Any surface not listed falls back to discovery (code flow) order.
_NATURAL_ORDER: dict[str, list[str]] = {
    "./semiring": [
        "Semiring",
        "Star2x2",
        "MatrixElimination",
    ],
    "./reducer": [
        "StateReducer",
        "TropicalReducer",
        "WorkingMatrix",
        "ReduceSemiringAcrossSubdomains",
    ],
    "./adapter": [
        "Objective",
        "NodeRegistry",
    ],
    "./adapter/otel": [
        "OTelSpanAdapter",
    ],
    "./detector": [
        "PathShiftDetector",
        "RegimeShiftDetector",
        "SQLiteCalibrationStore",
    ],
    "./streaming": [
        "SubdomainWorker",
        "BoundaryCoordinator",
    ],
}


@dataclass
class SpecEntry:
    subtest: str
    statement: str
    status: str  # "PASS" | "FAIL"


@dataclass
class SpecSurface:
    name: str
    source_tests: list[str] = field(default_factory=list)
    entries: list[SpecEntry] = field(default_factory=list)


def _humanize_test_name(raw: str) -> str:
    """Convert Go's underscore-encoded subtest name into readable prose."""
    return raw.replace("_", " ").strip()


def _surface_name_from_test(test_name: str) -> str:
    """Extract the specable surface prefix from a Go test function name."""
    # e.g., TestStar2x2_Properties -> Star2x2
    stripped = test_name.removeprefix("Test")
    return stripped.split("_", maxsplit=1)[0] or stripped


def _git_head_sha(repo_root: Path) -> str:
    proc = subprocess.run(
        ["git", "rev-parse", "--short", "HEAD"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        check=False,
    )
    return proc.stdout.strip() if proc.returncode == 0 else "unknown"


def _run_go_test_json(go_dir: Path, pkg: str) -> list[dict]:
    proc = subprocess.run(
        ["go", "test", "-json", pkg],
        cwd=go_dir,
        capture_output=True,
        text=True,
        check=False,
    )
    events: list[dict] = []
    for line in proc.stdout.splitlines():
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            events.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    if proc.returncode != 0 and not events:
        raise RuntimeError(f"go test -json {pkg} failed:\n{proc.stderr or proc.stdout}")
    return events


def extract_spec_surfaces(events: list[dict], pkg: str) -> list[SpecSurface]:
    """Extract RFC 2119 specable entries grouped by surface in natural order."""
    surfaces: dict[str, SpecSurface] = {}
    order_seen: list[str] = []

    for ev in events:
        action = ev.get("Action")
        if action not in ("pass", "fail"):
            continue
        full_test = ev.get("Test")
        if not full_test:
            continue
        # Only inspect leaf subtests or standalone test names matching RFC 2119.
        if "/" in full_test:
            parent, leaf = full_test.split("/", maxsplit=1)
        else:
            parent, leaf = full_test, full_test

        humanized = _humanize_test_name(leaf)
        if not _RFC2119_RE.search(humanized):
            continue

        surface_name = _surface_name_from_test(parent)
        if surface_name not in surfaces:
            surfaces[surface_name] = SpecSurface(name=surface_name)
            order_seen.append(surface_name)
        if parent not in surfaces[surface_name].source_tests:
            surfaces[surface_name].source_tests.append(parent)

        surfaces[surface_name].entries.append(
            SpecEntry(
                subtest=leaf,
                statement=humanized,
                status="PASS" if action == "pass" else "FAIL",
            )
        )

    preferred = _NATURAL_ORDER.get(pkg, [])
    ordered_names = [name for name in preferred if name in surfaces]
    for name in order_seen:
        if name not in ordered_names:
            ordered_names.append(name)

    return [surfaces[name] for name in ordered_names]


def _go_doc_for_surface(go_dir: Path, pkg: str, surface_name: str) -> str:
    """Return the `go doc` summary for an exported/unexported symbol matching surface_name."""
    proc = subprocess.run(
        ["go", "doc", "-u", pkg, surface_name],
        cwd=go_dir,
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        return ""
    lines = [line.rstrip() for line in proc.stdout.strip().splitlines()]
    # Drop the leading "package ..." header line that `go doc` prints.
    if lines and lines[0].startswith("package "):
        lines = lines[1:]
    while lines and not lines[0].strip():
        lines.pop(0)
    return "\n".join(lines).strip()


def render_spec_markdown(pkg: str, surface: SpecSurface, git_sha: str, doc_text: str = "") -> str:
    """Render a single specable surface as an RFC 2119 markdown specification."""
    source_list = ", ".join(f"`{t}`" for t in surface.source_tests)
    lines = [
        f"# Specification: `{surface.name}`",
        "",
    ]
    if doc_text:
        lines.extend(["```go", doc_text, "```", ""])
    lines.extend(
        [
            f"- **Package:** `go/{pkg.removeprefix('./')}`",
            f"- **Source Tests:** {source_list}",
            f"- **Verified SHA:** `{git_sha}`",
            "",
            "## Requirements & Invariants",
            "",
        ]
    )
    for entry in surface.entries:
        lines.append(f"- **[{entry.status}]** {entry.statement}")
    lines.append("")
    return "\n".join(lines)


def _discover_default_packages(go_dir: Path) -> list[str]:
    packages = list(_DEFAULT_PACKAGES)
    domain_dir = go_dir / "domain"
    if domain_dir.is_dir():
        for child in sorted(domain_dir.iterdir()):
            if child.is_dir() and any(child.glob("*.go")):
                packages.append(f"./domain/{child.name}")
    return packages


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Generate RFC 2119 specs from Go tests.")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--pkg", help="Go package path relative to go/ (e.g., ./semiring)")
    group.add_argument(
        "--all", action="store_true", help="Generate specs for all default Go packages"
    )
    parser.add_argument(
        "--out-dir",
        type=Path,
        default=None,
        help="Write one markdown file per specable surface into this directory (default: stdout)",
    )
    args = parser.parse_args(argv)

    repo_root = Path.cwd()
    go_dir = repo_root / "go"
    if not go_dir.is_dir():
        print("Error: run from repository root containing go/", file=sys.stderr)
        return 1

    git_sha = _git_head_sha(repo_root)
    packages = _discover_default_packages(go_dir) if args.all else [args.pkg]
    has_failure = False

    if args.out_dir is not None:
        args.out_dir.mkdir(parents=True, exist_ok=True)

    for pkg in packages:
        events = _run_go_test_json(go_dir, pkg)
        surfaces = extract_spec_surfaces(events, pkg)
        for surface in surfaces:
            if any(e.status == "FAIL" for e in surface.entries):
                has_failure = True
            doc_text = _go_doc_for_surface(go_dir, pkg, surface.name)
            md = render_spec_markdown(pkg, surface, git_sha, doc_text)
            if args.out_dir is not None:
                pkg_slug = pkg.removeprefix("./").replace("/", "-")
                out_path = args.out_dir / f"{pkg_slug}-{surface.name.lower()}.md"
                out_path.write_text(md, encoding="utf-8")
                print(f"Wrote {out_path} ({len(surface.entries)} specables)")
            else:
                print(md)

    return 1 if has_failure else 0


if __name__ == "__main__":
    raise SystemExit(main())

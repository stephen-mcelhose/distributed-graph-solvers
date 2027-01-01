"""Domain Solvers governance check (`make domain-check`, `make check`, & CI).

Verifies that every backticked `<domain>.<Symbol>` referenced in `go/domain/README.md`
exists as a declared Go type, function, or method in `go/domain/<domain>/*.go`.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent
GO_DOMAIN_DIR = REPO_ROOT / "go/domain"
DOMAIN_README = GO_DOMAIN_DIR / "README.md"

BACKTICK_RE = re.compile(r"`([^`\n]+)`")
DOMAIN_SYM_RE = re.compile(r"^([a-z][a-z0-9_]*)\.([A-Za-z][A-Za-z0-9_]*)(?:\(\))?$")


def collect_domain_symbols() -> dict[str, set[str]]:
    symbols: dict[str, set[str]] = {}
    decl_re = re.compile(
        r"^(?:type\s+([A-Za-z0-9_]+)\b|func\s+(?:\([^)]*\)\s*)?([A-Za-z0-9_]+)\s*[\[(])",
        re.MULTILINE,
    )
    for pkg_dir in sorted(GO_DOMAIN_DIR.iterdir()):
        if not pkg_dir.is_dir():
            continue
        names: set[str] = set()
        for go_file in pkg_dir.glob("*.go"):
            if go_file.name.endswith("_test.go"):
                continue
            text = go_file.read_text(encoding="utf-8")
            for m in decl_re.finditer(text):
                names.add(m.group(1) or m.group(2))
        symbols[pkg_dir.name] = names
    return symbols


def main() -> int:
    if not DOMAIN_README.exists():
        print(f"ERROR: missing {DOMAIN_README}", file=sys.stderr)
        return 1

    domain_symbols = collect_domain_symbols()
    text = DOMAIN_README.read_text(encoding="utf-8")
    errors: list[str] = []
    checked = 0

    for m in BACKTICK_RE.finditer(text):
        token = m.group(1).strip()
        dm = DOMAIN_SYM_RE.match(token)
        if not dm:
            continue
        pkg, sym = dm.group(1), dm.group(2)
        if pkg not in domain_symbols:
            continue
        checked += 1
        if sym not in domain_symbols[pkg]:
            errors.append(f"go/domain/README.md: `{pkg}.{sym}` not found in go/domain/{pkg}/")

    if errors:
        print("Domain solvers check FAILED:", file=sys.stderr)
        for err in errors:
            print(f"  - {err}", file=sys.stderr)
        return 1

    print(
        f"Domain solvers check OK: {checked} domain symbols verified across "
        f"{len(domain_symbols)} packages."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

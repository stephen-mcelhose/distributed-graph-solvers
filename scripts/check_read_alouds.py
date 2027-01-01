"""Verify clickable Domain Prose Read-Aloud anchors ([`Symbol`](path#L<line>))."""

from __future__ import annotations

import re
import sys
from pathlib import Path

_LINK_RE = re.compile(r"\[`([^`]+)`\]\(([^)#]+)#L(\d+)(?:-L\d+)?\)")
_README_FILES = (
    Path("README.md"),
    Path("go/adapter/README.md"),
    Path("go/detector/README.md"),
    Path("go/internal/sqliteadapter/README.md"),
)


def _expected_token(symbol: str) -> str:
    # For Receiver.Method or Type.Field, verify the trailing member identifier on the target line.
    return symbol.rsplit(".", maxsplit=1)[-1]


def _iter_readme_files(repo_root: Path) -> list[Path]:
    files = list(_README_FILES)
    domain_dir = repo_root / "go" / "domain"
    if domain_dir.is_dir():
        for path in sorted(domain_dir.glob("*/README.md")):
            files.append(path.relative_to(repo_root))
    return files


def check_read_aloud_links(repo_root: Path) -> list[str]:
    errors: list[str] = []
    for rel_readme in _iter_readme_files(repo_root):
        readme_path = repo_root / rel_readme
        if not readme_path.exists():
            continue
        text = readme_path.read_text(encoding="utf-8")
        for match in _LINK_RE.finditer(text):
            symbol, rel_target, line_str = match.groups()
            if rel_target.startswith(("http://", "https://")):
                continue
            line_num = int(line_str)
            target_path = (readme_path.parent / rel_target).resolve()
            if not target_path.exists():
                errors.append(f"{rel_readme}: missing target {rel_target} for `{symbol}`")
                continue
            lines = target_path.read_text(encoding="utf-8").splitlines()
            if line_num < 1 or line_num > len(lines):
                errors.append(
                    f"{rel_readme}: {rel_target}#L{line_num} out of range (1..{len(lines)}) for `{symbol}`"
                )
                continue
            if symbol.endswith((".go", ".py", ".lean")):
                continue
            token = _expected_token(symbol)
            target_line = lines[line_num - 1]
            if token not in target_line:
                errors.append(
                    f"{rel_readme}: {rel_target}#L{line_num} expected `{token}`, got: {target_line.strip()!r}"
                )
    return errors


if __name__ == "__main__":
    root = Path.cwd()
    failures = check_read_aloud_links(root)
    if failures:
        for failure in failures:
            print(f"FAIL: {failure}", file=sys.stderr)
        sys.exit(1)
    print("All Domain Prose Read-Aloud anchors verified.")

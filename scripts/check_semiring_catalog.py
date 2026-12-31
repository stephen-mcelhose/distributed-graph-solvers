"""Semiring RFD Catalog governance & maintenance tool (`make catalog-check`, `make catalog-links`).

Verifies that `docs/semiring-catalog/` stays mechanically synced with the codebase:
  1. 1:1 correspondence between `go/semiring/<rig>.go` and `docs/semiring-catalog/<rig>.md`,
     and every card is indexed in `docs/semiring-catalog/README.md`.
  2. Every backticked repo path (`go/...`, `src/...`, `formal/...`, `docs/...`, `learn/...`)
     referenced in a catalog card exists on disk.
  3. Every backticked `<domain>.<Symbol>` (for `go/domain/<domain>`) exists as a declared
     Go type, function, or method in `go/domain/<domain>/*.go`.
  4. Every backticked `<Name>Guard` exists as a declared function in `go/reducer/guards.go`.
  5. With `--check-links`: verifies every external `https://` URL in `docs/semiring-catalog/`
     and `.github/ISSUE_TEMPLATE/` resolves (using the DOI Handle API for `doi.org/` links so
     publisher bot-walls don't mask real 404 DOIs).
"""

from __future__ import annotations

import argparse
import json
import re
import ssl
import sys
import urllib.error
import urllib.request
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent
GO_SEMIRING_DIR = REPO_ROOT / "go/semiring"
GO_DOMAIN_DIR = REPO_ROOT / "go/domain"
GUARDS_FILE = REPO_ROOT / "go/reducer/guards.go"
CATALOG_DIR = REPO_ROOT / "docs/semiring-catalog"
TEMPLATES_DIR = REPO_ROOT / ".github/ISSUE_TEMPLATE"

NON_RIG_GO_FILES: frozenset[str] = frozenset({"doc.go", "semiring.go", "schur.go"})
BACKTICK_RE = re.compile(r"`([^`\n]+)`")
URL_RE = re.compile(r"https://[^\s)>\]`\"']+")
DOMAIN_SYM_RE = re.compile(r"^([a-z][a-z0-9_]*)\.([A-Za-z][A-Za-z0-9_]*)(?:\(\))?$")
GUARD_RE = re.compile(r"^([A-Z][A-Za-z0-9_]*Guard)(?:\(.*\))?$")
PATH_PREFIXES = ("go/", "src/", "formal/", "docs/", "learn/", "scripts/")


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


def collect_guard_symbols() -> set[str]:
    text = GUARDS_FILE.read_text(encoding="utf-8")
    return set(re.findall(r"^func\s+([A-Z][A-Za-z0-9_]*Guard)\s*[\[(]", text, re.MULTILINE))


def _build_ssl_context() -> ssl.SSLContext:
    ctx = ssl.create_default_context()
    # Relax OpenSSL 3.4+ strict key-usage check for corporate proxy root CAs while keeping TLS verification active.
    ctx.verify_flags &= ~getattr(ssl, "VERIFY_X509_STRICT", 0)
    return ctx


def check_url(url: str, ssl_ctx: ssl.SSLContext) -> str | None:
    if url.startswith("https://doi.org/"):
        doi = url.removeprefix("https://doi.org/")
        api_url = f"https://doi.org/api/handles/{doi}"
        req = urllib.request.Request(api_url, headers={"User-Agent": "dgs-catalog-check/1.0"})
        try:
            with urllib.request.urlopen(req, timeout=10, context=ssl_ctx) as resp:
                data = json.loads(resp.read().decode("utf-8"))
                if data.get("responseCode") == 1:
                    return None
                return f"{url}: DOI handle responseCode={data.get('responseCode')}"
        except (urllib.error.URLError, TimeoutError, json.JSONDecodeError) as exc:
            return f"{url}: DOI lookup failed ({exc})"

    req = urllib.request.Request(
        url,
        headers={"User-Agent": "Mozilla/5.0 (compatible; dgs-catalog-check/1.0)"},
    )
    try:
        with urllib.request.urlopen(req, timeout=10, context=ssl_ctx) as resp:
            if resp.status < 400:
                return None
            return f"{url}: HTTP {resp.status}"
    except urllib.error.HTTPError as exc:
        if exc.code == 405:  # HEAD/method quirk
            return None
        return f"{url}: HTTP {exc.code}"
    except (urllib.error.URLError, TimeoutError) as exc:
        return f"{url}: request failed ({exc})"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify docs/semiring-catalog/ sync and symbols.")
    parser.add_argument(
        "--check-links",
        action="store_true",
        help="Also verify all external https:// URLs (live network check).",
    )
    args = parser.parse_args(argv)

    errors: list[str] = []

    # 1. 1:1 file sync between go/semiring/<rig>.go and docs/semiring-catalog/<rig>.md
    go_rigs = {
        p.stem
        for p in GO_SEMIRING_DIR.glob("*.go")
        if not p.name.endswith("_test.go") and p.name not in NON_RIG_GO_FILES
    }
    catalog_cards = {p.stem for p in CATALOG_DIR.glob("*.md") if p.name != "README.md"}

    for missing in sorted(go_rigs - catalog_cards):
        errors.append(f"docs/semiring-catalog/{missing}.md missing for go/semiring/{missing}.go")
    for orphan in sorted(catalog_cards - go_rigs):
        errors.append(f"docs/semiring-catalog/{orphan}.md has no matching go/semiring/{orphan}.go")

    readme_path = CATALOG_DIR / "README.md"
    readme_text = readme_path.read_text(encoding="utf-8")
    for card in sorted(catalog_cards):
        if f"({card}.md)" not in readme_text:
            errors.append(f"docs/semiring-catalog/README.md does not link to `{card}.md`")

    # 2–4. Verify file paths, domain symbols, and Guard symbols across all catalog cards
    domain_symbols = collect_domain_symbols()
    guard_symbols = collect_guard_symbols()

    for md_path in sorted(CATALOG_DIR.glob("*.md")):
        rel = md_path.relative_to(REPO_ROOT)
        text = md_path.read_text(encoding="utf-8")
        for m in BACKTICK_RE.finditer(text):
            token = m.group(1).strip()

            # File path check
            if token.startswith(PATH_PREFIXES) and "*" not in token and "<" not in token:
                target = REPO_ROOT / token.rstrip("/")
                if not target.exists():
                    errors.append(f"{rel}: referenced path `{token}` does not exist")
                continue

            # Domain symbol check
            dm = DOMAIN_SYM_RE.match(token)
            if dm and dm.group(1) in domain_symbols:
                pkg, sym = dm.group(1), dm.group(2)
                if sym not in domain_symbols[pkg]:
                    errors.append(f"{rel}: `{pkg}.{sym}` not found in go/domain/{pkg}/")
                continue

            # Guard function check
            gm = GUARD_RE.match(token)
            if gm and "*" not in gm.group(1):
                guard_name = gm.group(1)
                if guard_name not in guard_symbols:
                    errors.append(f"{rel}: guard `{guard_name}` not found in go/reducer/guards.go")

    # 5. Optional live link verification
    checked_urls = 0
    if args.check_links:
        urls: set[str] = set()
        for folder in (CATALOG_DIR, TEMPLATES_DIR):
            if folder.exists():
                for md in folder.glob("*.md"):
                    for u in URL_RE.findall(md.read_text(encoding="utf-8")):
                        urls.add(u.rstrip(".,;)"))
        ssl_ctx = _build_ssl_context()
        for url in sorted(urls):
            checked_urls += 1
            err = check_url(url, ssl_ctx)
            if err:
                errors.append(f"broken link: {err}")

    if errors:
        print("Semiring catalog check FAILED:", file=sys.stderr)
        for err in errors:
            print(f"  - {err}", file=sys.stderr)
        return 1

    extra = f", {checked_urls} live URLs verified" if args.check_links else ""
    print(
        f"Semiring catalog check OK: {len(catalog_cards)}/{len(go_rigs)} cards synced, "
        f"all paths/domain-solvers/guards verified{extra}."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

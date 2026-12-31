"""Layer 4 Formal Verification Governance check (`make verify-formal`, `make check`, & CI).

Verifies:
  1. Zero soundness escapes (`sorry`, `sorryAx`, `admit`, `axiom`, `unsafe`, `opaque`,
     `native_decide`, `implemented_by`, `extern`, `partial`, `ofReduceBool`,
     `trustCompiler`, `skipKernelTC`, `elab`, `macro`, `run_cmd`) exist anywhere in
     `formal/DGS.lean` or `formal/DGS/**/*.lean` after lexically stripping `--` line
     comments, nested `/- ... -/` block comments, char literals (`'...'`), and non-code
     segments of string / interpolated `s!"...{expr}..."` literals.
  2. Every proof module under `formal/DGS/` (except executable `formal/DGS/Oracle.lean`)
     is imported by `formal/DGS.lean` so no module can silently go uncompiled.
  3. Every math trick `T-01`..`T-XX` in `docs/math-toolbox.md` is explicitly mapped
     either to non-empty verified Lean 4 theorem(s) or to a non-empty exemption, with
     no stale keys.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent
FORMAL_ROOT = REPO_ROOT / "formal"
FORMAL_DIR = FORMAL_ROOT / "DGS"
ROOT_MODULE = FORMAL_ROOT / "DGS.lean"
ORACLE_MODULE = FORMAL_DIR / "Oracle.lean"
TOOLBOX_PATH = REPO_ROOT / "docs/math-toolbox.md"
GO_SEMIRING_DIR = REPO_ROOT / "go/semiring"
CATALOG_DIR = REPO_ROOT / "docs/semiring-catalog"
NON_RIG_GO_FILES: frozenset[str] = frozenset({"doc.go", "semiring.go", "schur.go"})

FORBIDDEN_TOKENS: tuple[str, ...] = (
    "sorry",
    "sorryAx",
    "admit",
    "axiom",
    "unsafe",
    "opaque",
    "native_decide",
    "implemented_by",
    "extern",
    "partial",
    "ofReduceBool",
    "trustCompiler",
    "skipKernelTC",
    "elab",
    "macro",
    "run_cmd",
)
FORBIDDEN_RE = re.compile(r"\b(" + "|".join(FORBIDDEN_TOKENS) + r")\b")
THEOREM_RE = re.compile(
    r"^\s*(?:@\[[^\]]+\]\s*)*theorem\s+([A-Za-z0-9_']+)",
    re.MULTILINE,
)

# Authoritative mapping from docs/math-toolbox.md tricks to Lean 4 theorems (or exemptions).
TRICK_TO_THEOREMS: dict[str, list[str] | str] = {
    "T-01": ["frobenius_condition_number_is_scale_invariant"],
    "T-02": [
        "fundamental_shift_recovers_stochastic_complement",
        "dag_nilpotent_fundamental_inverse",
        "stochastic_complement_is_stochastic",
    ],
    "T-03": ["survival_conditioning_is_stochastic"],
    "T-04": [
        "star2x2_satisfies_left_unfolding",
        "star2x2_satisfies_right_unfolding",
        "star2x2_naive_formula_double_counts_counterexample",
        "eliminate_two_nodes_equals_two_single_steps",
        "eliminate_one_node_is_order_invariant",
    ],
    "T-05": [
        "block_diagonal_star_unfolds",
        "block_diagonal_inv",
        "scatter_gather_equals_monolithic_when_separated",
        "scatter_gather_over_star_semiring",
        "backdoor_edge_breaks_scatter_gather_counterexample",
    ],
    "T-06": "sql-only (SQLite NULL coalescing & UNION ALL fill-in, tested via C-01/C-02)",
    "T-07": [
        "kron_reduction_preserves_zero_row_sums",
        "gaussian_block_inverse_matches_schur_complement",
    ],
    "T-08": "numeric-only (GTH subtraction-free floating-point cancellation reserve)",
    "T-09": "numeric-only (IEEE-754 log1p/expm1 exponent underflow avoidance)",
    "T-10": ["expected_sojourn_is_unique_and_nonnegative"],
    "T-11": "io-only (OTLP child span interval-union clock clamping, tested via rapid)",
    "T-12": ["streaming_delta_update_equals_full_resum"],
    "T-13": [
        "dual_star_unfolds_left",
        "dual_star_sum",
        "dual_star_product",
    ],
}


def strip_lean_comments_and_strings(source: str) -> str:
    """Strip `--` line comments, nested `/- ... -/` block comments, char literals (`'...'`),
    and plain string text while preserving `{...}` code inside interpolated `s!"..."` strings
    and preserving exact line numbers."""
    out: list[str] = []
    i = 0
    n = len(source)
    block_depth = 0
    # Stack of active string modes: each entry is (is_interpolated, brace_depth_inside_interp).
    # When top entry has brace_depth > 0, we are scanning live Lean code inside `{...}`!
    str_stack: list[list[int]] = []  # [is_interp (0|1), brace_depth]

    def in_string_text() -> bool:
        return bool(str_stack) and str_stack[-1][1] == 0

    while i < n:
        ch = source[i]
        nxt = source[i + 1] if i + 1 < n else ""

        if block_depth > 0:
            if ch == "/" and nxt == "-":
                block_depth += 1
                out.append("  ")
                i += 2
            elif ch == "-" and nxt == "/":
                block_depth -= 1
                out.append("  ")
                i += 2
            elif ch == "\n":
                out.append("\n")
                i += 1
            else:
                out.append(" ")
                i += 1
            continue

        if in_string_text():
            is_interp = bool(str_stack[-1][0])
            if ch == "\\" and i + 1 < n:
                out.append("  ")
                i += 2
            elif is_interp and ch == "{":
                str_stack[-1][1] = 1
                out.append(" ")
                i += 1
            elif ch == '"':
                str_stack.pop()
                out.append(" ")
                i += 1
            elif ch == "\n":
                out.append("\n")
                i += 1
            else:
                out.append(" ")
                i += 1
            continue

        # Live Lean code (top-level or inside `{...}` of an interpolated string):
        if str_stack and str_stack[-1][1] > 0:
            if ch == "{":
                str_stack[-1][1] += 1
                out.append(ch)
                i += 1
                continue
            if ch == "}":
                str_stack[-1][1] -= 1
                out.append(" " if str_stack[-1][1] == 0 else ch)
                i += 1
                continue

        if ch == "/" and nxt == "-":
            block_depth = 1
            out.append("  ")
            i += 2
        elif ch == "-" and nxt == "-":
            while i < n and source[i] != "\n":
                out.append(" ")
                i += 1
        elif ch == "'":
            # Lean char literal: `'a'`, `'"'`, `'\''`, `'\n'`, `'\x41'`, etc.
            # Guard against prime identifiers like `x'` by requiring a closing `'` on same line
            # without unescaped newline and starting after non-identifier char.
            prev_ch = source[i - 1] if i > 0 else " "
            if not (prev_ch.isalnum() or prev_ch in "_'"):
                j = i + 1
                if j < n and source[j] == "\\" and j + 1 < n:
                    j += 2
                elif j < n and source[j] != "\n":
                    j += 1
                while j < n and source[j] not in ("'", "\n") and (j - i) <= 8:
                    j += 1
                if j < n and source[j] == "'":
                    out.append(" " * (j - i + 1))
                    i = j + 1
                    continue
            out.append(ch)
            i += 1
        elif ch == '"':
            # Detect interpolated string prefix like `s!"` or `m!"`.
            is_interp = (
                i >= 2
                and source[i - 1] == "!"
                and source[i - 2].isalpha()
                and (i == 2 or not (source[i - 3].isalnum() or source[i - 3] == "_"))
            )
            str_stack.append([1 if is_interp else 0, 0])
            out.append(" ")
            i += 1
        else:
            out.append(ch)
            i += 1

    return "".join(out)


def main() -> int:
    errors: list[str] = []
    dgs_files = sorted(FORMAL_DIR.rglob("*.lean"))
    if not dgs_files:
        print(f"ERROR: no Lean files found under {FORMAL_DIR}", file=sys.stderr)
        return 1

    scan_files = ([ROOT_MODULE] if ROOT_MODULE.exists() else []) + dgs_files

    # 1. Check root module imports every proof module (except executable formal/DGS/Oracle.lean).
    if not ROOT_MODULE.exists():
        errors.append(f"missing root Lean library file: {ROOT_MODULE}")
    else:
        root_imports = set(
            re.findall(
                r"^\s*import\s+([A-Za-z0-9_.]+)",
                strip_lean_comments_and_strings(ROOT_MODULE.read_text(encoding="utf-8")),
                re.MULTILINE,
            )
        )
        for path in dgs_files:
            if path.resolve() == ORACLE_MODULE.resolve():
                continue
            rel = path.relative_to(FORMAL_ROOT).with_suffix("")
            mod_name = ".".join(rel.parts)
            if mod_name not in root_imports:
                errors.append(
                    f"{ROOT_MODULE}: missing `import {mod_name}` (module would not be built)"
                )

    # 2. Check zero soundness escapes and collect all verified theorems.
    all_theorems: set[str] = set()
    for path in scan_files:
        raw = path.read_text(encoding="utf-8")
        cleaned = strip_lean_comments_and_strings(raw)
        for idx, line in enumerate(cleaned.splitlines(), 1):
            m = FORBIDDEN_RE.search(line)
            if m:
                errors.append(
                    f"{path.relative_to(REPO_ROOT)}:{idx}: forbidden soundness escape `{m.group(1)}`"
                )
        for m in THEOREM_RE.finditer(cleaned):
            all_theorems.add(m.group(1))

    # 3. Verify every trick in docs/math-toolbox.md is accounted for (and no stale/empty entries).
    toolbox_text = TOOLBOX_PATH.read_text(encoding="utf-8")
    discovered_tricks = sorted(set(re.findall(r"### Trick (T-\d+)", toolbox_text)))

    for trick in discovered_tricks:
        if trick not in TRICK_TO_THEOREMS:
            errors.append(
                f"{TOOLBOX_PATH.relative_to(REPO_ROOT)}: {trick} is missing from "
                "TRICK_TO_THEOREMS in scripts/check_formal_sync.py — add a Lean 4 theorem "
                "or explicit exemption"
            )
            continue
        mapping = TRICK_TO_THEOREMS[trick]
        if isinstance(mapping, list):
            if not mapping:
                errors.append(f"{trick}: TRICK_TO_THEOREMS entry must not be an empty list")
            for thm in mapping:
                if thm not in all_theorems:
                    errors.append(
                        f"{trick}: mapped theorem `{thm}` not found in "
                        f"{FORMAL_DIR.relative_to(REPO_ROOT)}"
                    )
        elif not mapping.strip():
            errors.append(f"{trick}: TRICK_TO_THEOREMS exemption string must not be empty")

    stale = sorted(set(TRICK_TO_THEOREMS) - set(discovered_tricks))
    for trick in stale:
        errors.append(
            f"TRICK_TO_THEOREMS contains stale key `{trick}` not found in "
            f"{TOOLBOX_PATH.relative_to(REPO_ROOT)}"
        )

    # 4. Verify 1:1 sync between go/semiring/<rig>.go and docs/semiring-catalog/<rig>.md.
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

    if errors:
        print("Formal verification sync FAILED:", file=sys.stderr)
        for err in errors:
            print(f"  - {err}", file=sys.stderr)
        return 1

    print(
        f"Formal verification sync OK: {len(scan_files)} Lean files, "
        f"{len(all_theorems)} verified theorems, {len(discovered_tricks)}/{len(discovered_tricks)} "
        f"math-toolbox tricks accounted for, {len(catalog_cards)}/{len(go_rigs)} semiring catalog cards synced, "
        "0 soundness escapes."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

"""Layer 4 Formal Verification Governance check (`make verify-formal`).

Verifies:
  1. Zero `sorry`s exist anywhere in `formal/DGS/*.lean`.
  2. Every math trick `T-01`..`T-XX` in `docs/math-toolbox.md` is explicitly mapped
     either to a verified Lean 4 theorem in `formal/DGS/*.lean` or to a documented
     numeric/IO-only exemption.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

FORMAL_DIR = Path("formal/DGS")
TOOLBOX_PATH = Path("docs/math-toolbox.md")

# Authoritative mapping from docs/math-toolbox.md tricks to Lean 4 theorems (or exemptions).
TRICK_TO_THEOREMS: dict[str, list[str] | str] = {
    "T-01": "numeric-only (IEEE-754 kappa_F conditioning threshold, tested via rapid & C-06)",
    "T-02": ["fundamental_shift_recovers_stochastic_complement",
             "stochastic_complement_preserves_row_sums"],
    "T-03": ["survival_conditioning_produces_stochastic_rows"],
    "T-04": ["star2x2_satisfies_left_unfolding", "star2x2_avoids_cycle_double_counting",
             "eliminateTwoNodes_equals_two_single_steps"],
    "T-05": ["scatter_gather_equals_monolithic_when_separated",
             "backdoor_edge_breaks_scatter_gather_counterexample"],
    "T-06": "sql-only (SQLite NULL coalescing & UNION ALL fill-in, tested via C-01/C-02)",
    "T-07": ["kron_reduction_preserves_zero_row_sums"],
    "T-08": "numeric-only (GTH subtraction-free floating-point cancellation reserve)",
    "T-09": "numeric-only (IEEE-754 log1p/expm1 exponent underflow avoidance)",
    "T-10": ["fundamental_shift_recovers_stochastic_complement"],
    "T-11": "io-only (OTLP child span interval-union clock clamping, tested via rapid)",
}


def main() -> int:
    errors: list[str] = []
    lean_files = sorted(FORMAL_DIR.glob("*.lean"))
    if not lean_files:
        print(f"ERROR: no Lean files found under {FORMAL_DIR}", file=sys.stderr)
        return 1

    all_theorems: set[str] = set()
    for path in lean_files:
        text = path.read_text(encoding="utf-8")
        for idx, line in enumerate(text.splitlines(), 1):
            stripped = line.split("--", 1)[0]
            if re.search(r"\bsorry\b", stripped):
                errors.append(f"{path}:{idx}: forbidden `sorry` found")
        for m in re.finditer(r"^\s*theorem\s+([A-Za-z0-9_']+)", text, re.MULTILINE):
            all_theorems.add(m.group(1))

    toolbox_text = TOOLBOX_PATH.read_text(encoding="utf-8")
    discovered_tricks = sorted(set(re.findall(r"### Trick (T-\d+)", toolbox_text)))

    for trick in discovered_tricks:
        if trick not in TRICK_TO_THEOREMS:
            errors.append(
                f"{TOOLBOX_PATH}: {trick} is missing from TRICK_TO_THEOREMS in "
                "scripts/check_formal_sync.py — add a Lean 4 theorem or explicit exemption"
            )
            continue
        mapping = TRICK_TO_THEOREMS[trick]
        if isinstance(mapping, list):
            for thm in mapping:
                if thm not in all_theorems:
                    errors.append(f"{trick}: mapped theorem `{thm}` not found in {FORMAL_DIR}")

    if errors:
        print("Formal verification sync FAILED:", file=sys.stderr)
        for err in errors:
            print(f"  - {err}", file=sys.stderr)
        return 1

    print(
        f"Formal verification sync OK: {len(lean_files)} Lean files, "
        f"{len(all_theorems)} verified theorems, {len(discovered_tricks)}/{len(discovered_tricks)} "
        "math-toolbox tricks accounted for, 0 sorrys."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

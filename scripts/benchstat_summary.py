"""Offline benchstat-compatible summary for Go testing.B outputs.

Parses one or more Go `-benchmem -count=N` files, reports per-benchmark
median, IQR, 95% seeded bootstrap CI, B/op, and allocs/op, and optionally
compares two benchmark series (baseline vs candidate) with exact two-sided
Mann-Whitney U p-values and geomean speedup.
"""

from __future__ import annotations

import argparse
import re
from collections import defaultdict
from pathlib import Path

import numpy as np
from scipy.stats import mannwhitneyu

_BENCH_RE = re.compile(
    r"^(Benchmark\S+)\s+(\d+)\s+([\d.]+)\s+ns/op"
    r"(?:\s+([\d.]+)\s+B/op\s+([\d.]+)\s+allocs/op)?"
)


def parse_go_bench(paths: list[Path]) -> dict[str, dict[str, list[float]]]:
    data: dict[str, dict[str, list[float]]] = defaultdict(
        lambda: {"ns": [], "bytes": [], "allocs": []}
    )
    for path in paths:
        for line in path.read_text(encoding="utf-8").splitlines():
            m = _BENCH_RE.match(line.strip())
            if not m:
                continue
            name, _iters, ns_s, b_s, a_s = m.groups()
            data[name]["ns"].append(float(ns_s))
            if b_s is not None:
                data[name]["bytes"].append(float(b_s))
            if a_s is not None:
                data[name]["allocs"].append(float(a_s))
    return dict(data)


def _median_ci95(values: list[float], seed: int = 42) -> tuple[float, float, float, float]:
    arr = np.asarray(values, dtype=np.float64)
    med = float(np.median(arr))
    iqr = float(np.percentile(arr, 75) - np.percentile(arr, 25))
    rng = np.random.default_rng(seed)
    idx = rng.integers(0, len(arr), size=(2000, len(arr)))
    boots = np.median(arr[idx], axis=1)
    lo, hi = np.percentile(boots, [2.5, 97.5])
    return med, iqr, float(lo), float(hi)


def print_summary(paths: list[Path]) -> None:
    parsed = parse_go_bench(paths)
    print(
        f"{'Benchmark':<68} {'n':>3} {'med(ms)':>9} {'IQR(ms)':>8} "
        f"{'95% CI(ms)':>21} {'B/op':>10} {'allocs':>7}"
    )
    print("-" * 132)
    for name, metrics in parsed.items():
        ms = [v / 1e6 for v in metrics["ns"]]
        med, iqr, lo, hi = _median_ci95(ms)
        b_op = int(round(float(np.median(metrics["bytes"])))) if metrics["bytes"] else 0
        allocs = int(round(float(np.median(metrics["allocs"])))) if metrics["allocs"] else 0
        print(
            f"{name:<68} {len(ms):>3} {med:>9.4f} {iqr:>8.4f} "
            f"[{lo:>8.4f}, {hi:>8.4f}] {b_op:>10d} {allocs:>7d}"
        )


def print_compare(base_path: Path, cand_path: Path) -> None:
    base = parse_go_bench([base_path])
    cand = parse_go_bench([cand_path])
    # Strip trailing -<cpu> suffix so -cpu=1 vs -cpu=4/-cpu=8 can be compared directly.
    strip_cpu = lambda k: re.sub(r"-\d+$", "", k)  # noqa: E731
    base_norm = {strip_cpu(k): v for k, v in base.items()}
    cand_norm = {strip_cpu(k): v for k, v in cand.items()}

    ratios: list[float] = []
    print(f"{'Benchmark':<62} {'base(ms)':>9} {'cand(ms)':>9} {'delta':>9} {'p-val':>9}")
    print("-" * 104)
    for name, b_metrics in base_norm.items():
        if name not in cand_norm:
            continue
        b_ms = [v / 1e6 for v in b_metrics["ns"]]
        c_ms = [v / 1e6 for v in cand_norm[name]["ns"]]
        b_med = float(np.median(b_ms))
        c_med = float(np.median(c_ms))
        pct = ((c_med - b_med) / b_med) * 100.0 if b_med > 0 else 0.0
        _, pval = mannwhitneyu(b_ms, c_ms, alternative="two-sided", method="exact")
        if b_med > 0 and c_med > 0:
            ratios.append(c_med / b_med)
        print(f"{name:<62} {b_med:>9.4f} {c_med:>9.4f} {pct:>+8.2f}% {pval:>9.4f}")
    if ratios:
        geomean_pct = (float(np.exp(np.mean(np.log(ratios)))) - 1.0) * 100.0
        print(f"\ngeomean delta: {geomean_pct:+.2f}% across {len(ratios)} matched benchmarks")


def main() -> None:
    parser = argparse.ArgumentParser(description="benchstat-compatible Go benchmark summary.")
    parser.add_argument("files", nargs="+", type=Path)
    parser.add_argument("--compare", action="store_true", help="Compare two files (base cand)")
    args = parser.parse_args()
    if args.compare:
        if len(args.files) != 2:
            raise SystemExit("--compare requires exactly two files: <base> <cand>")
        print_compare(args.files[0], args.files[1])
    else:
        print_summary(args.files)


if __name__ == "__main__":
    main()

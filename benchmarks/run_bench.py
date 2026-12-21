"""Type-only stub for honest SQL vs LAPACK benchmark runner (I/O included)."""

from __future__ import annotations

from pathlib import Path


def run_benchmarks(db_path: Path) -> None:
    raise NotImplementedError

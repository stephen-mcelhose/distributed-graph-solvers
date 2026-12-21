"""Type-only stub for building a repeatable file-backed SQLite benchmark database."""

from __future__ import annotations

from pathlib import Path


def seed_benchmark_database(db_path: Path, seed: int = 42) -> None:
    raise NotImplementedError

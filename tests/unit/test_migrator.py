"""Smoke tests for repeatable SQLite schema migrations."""

from __future__ import annotations

import sqlite3

from dgs.db.migrator import apply_migrations


def test_apply_migrations_is_idempotent(migrated_db: sqlite3.Connection) -> None:
    second_run = apply_migrations(migrated_db)
    assert second_run == []

    tables = {
        row[0]
        for row in migrated_db.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table'"
        ).fetchall()
    }
    assert {
        "schema_migrations",
        "matrix_datasets",
        "dataset_capturing_states",
        "system_matrix",
        "reduction_runs",
        "telemetry_stream",
        "measurement_windows",
        "detector_decoders",
        "suggested_optimizations",
    }.issubset(tables)

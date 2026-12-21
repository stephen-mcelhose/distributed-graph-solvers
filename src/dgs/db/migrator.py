"""Deterministic, idempotent SQL migration runner for SQLite."""

from __future__ import annotations

import sqlite3
from pathlib import Path

DEFAULT_MIGRATIONS_DIR = Path(__file__).resolve().parents[3] / "migrations"


def apply_migrations(
    connection: sqlite3.Connection,
    migrations_dir: Path = DEFAULT_MIGRATIONS_DIR,
) -> list[str]:
    """Apply all unapplied numbered .sql files in lexical order.

    Returns the list of newly applied migration filenames.
    """
    connection.execute("PRAGMA foreign_keys = ON;")
    connection.execute(
        """
        CREATE TABLE IF NOT EXISTS schema_migrations (
            version TEXT PRIMARY KEY,
            applied_at TEXT NOT NULL DEFAULT (datetime('now'))
        )
        """
    )

    applied_rows = connection.execute("SELECT version FROM schema_migrations").fetchall()
    already_applied = {row[0] for row in applied_rows}

    sql_files = sorted(migrations_dir.glob("*.sql"))
    newly_applied: list[str] = []

    for sql_file in sql_files:
        version = sql_file.name
        if version in already_applied:
            continue
        script = sql_file.read_text(encoding="utf-8")
        with connection:
            connection.executescript(script)
            connection.execute(
                "INSERT INTO schema_migrations (version) VALUES (?)",
                (version,),
            )
        newly_applied.append(version)

    return newly_applied

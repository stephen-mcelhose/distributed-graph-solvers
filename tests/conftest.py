"""Shared pytest fixtures for migrated SQLite databases."""

from __future__ import annotations

import sqlite3
from collections.abc import Iterator

import pytest

from dgs.db.migrator import apply_migrations


@pytest.fixture
def migrated_db() -> Iterator[sqlite3.Connection]:
    """Fresh in-memory SQLite connection with all numbered migrations applied."""
    conn = sqlite3.connect(":memory:")
    apply_migrations(conn)
    try:
        yield conn
    finally:
        conn.close()

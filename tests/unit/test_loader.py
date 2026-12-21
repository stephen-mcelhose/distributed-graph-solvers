"""Unit tests for SqliteMatrixRepository (dense, sparse, node ordering, cleanup)."""

from __future__ import annotations

import sqlite3

import numpy as np
import pytest

from dgs.db.loader import SqliteMatrixRepository
from dgs.types import EdgeEntry, OperatorKind, StorageMode, SystemMatrixSpec


def test_save_and_load_dense_respects_requested_node_order(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    spec = SystemMatrixSpec(
        dataset_id="dense-order",
        all_nodes=(1, 2, 3),
        capturing_states=(3, 1),
        entries=(
            EdgeEntry(1, 1, 10.0),
            EdgeEntry(1, 2, 1.0),
            EdgeEntry(1, 3, 2.0),
            EdgeEntry(2, 1, 3.0),
            EdgeEntry(2, 2, 20.0),
            EdgeEntry(2, 3, 4.0),
            EdgeEntry(3, 1, 5.0),
            EdgeEntry(3, 2, 6.0),
            EdgeEntry(3, 3, 30.0),
        ),
        storage_mode=StorageMode.DENSE,
        operator_kind=OperatorKind.LINEAR_SCHUR,
        seed=7,
    )

    repo.save_dataset(spec)

    # Requesting non-ascending order (3, 1) must align rows & cols to (3, 1) (prevents C-05)
    got = repo.load_matrix("dense-order", ordered_nodes=(3, 1))
    want = np.array([[30.0, 5.0], [2.0, 10.0]])
    np.testing.assert_allclose(got, want, atol=1e-12)

    cap_rows = migrated_db.execute(
        """
        SELECT node_id FROM dataset_capturing_states
        WHERE dataset_id = ?
        ORDER BY position_idx
        """,
        ("dense-order",),
    ).fetchall()
    assert [r[0] for r in cap_rows] == [3, 1]


def test_save_and_load_sparse_preserves_implicit_zeros(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    spec = SystemMatrixSpec(
        dataset_id="sparse-4x4",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 2),
        entries=(
            EdgeEntry(1, 1, 4.0),
            EdgeEntry(2, 2, 4.0),
            EdgeEntry(1, 3, 1.0),
            EdgeEntry(3, 2, 1.0),
            EdgeEntry(3, 3, 2.0),
            EdgeEntry(4, 4, 2.0),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.LINEAR_SCHUR,
    )

    repo.save_dataset(spec)

    stored_count = migrated_db.execute(
        "SELECT COUNT(*) FROM system_matrix WHERE dataset_id = ?",
        ("sparse-4x4",),
    ).fetchone()[0]
    assert stored_count == 6

    got = repo.load_matrix("sparse-4x4", ordered_nodes=(1, 2, 3, 4))
    want = np.array(
        [
            [4.0, 0.0, 1.0, 0.0],
            [0.0, 4.0, 0.0, 0.0],
            [0.0, 1.0, 2.0, 0.0],
            [0.0, 0.0, 0.0, 2.0],
        ]
    )
    np.testing.assert_allclose(got, want, atol=1e-12)


def test_drop_intermediate_tables_cleans_up_and_rejects_bad_identifiers(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    migrated_db.execute("CREATE TABLE step_tmp_1 (x INT)")
    migrated_db.execute("CREATE TABLE step_tmp_2 (x INT)")

    repo.drop_intermediate_tables(["step_tmp_1", "step_tmp_2", "step_tmp_missing"])

    remaining = {
        r[0]
        for r in migrated_db.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table'"
        ).fetchall()
    }
    assert "step_tmp_1" not in remaining
    assert "step_tmp_2" not in remaining

    with pytest.raises(ValueError, match="invalid table identifier"):
        repo.drop_intermediate_tables(["step_tmp_1; DROP TABLE system_matrix"])

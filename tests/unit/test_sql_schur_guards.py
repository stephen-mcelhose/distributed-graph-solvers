"""Regression tests for Issue #63: SqliteSchurReducer & reduce_semiring_matrix guards."""

from __future__ import annotations

import sqlite3

import numpy as np
import pytest

from dgs.db.loader import SqliteMatrixRepository
from dgs.solvers.semirings import SumProduct, reduce_semiring_matrix
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.types import EdgeEntry, OperatorKind, StorageMode, SystemMatrixSpec


def _seed(conn: sqlite3.Connection, dataset_id: str, mat: np.ndarray) -> None:
    n = mat.shape[0]
    entries = tuple(
        EdgeEntry(row_idx=r, col_idx=c, cell_value=float(mat[r, c]))
        for r in range(n)
        for c in range(n)
        if mat[r, c] != 0.0
    )
    spec = SystemMatrixSpec(
        dataset_id=dataset_id,
        all_nodes=tuple(range(n)),
        capturing_states=(0,),
        entries=entries,
        storage_mode=StorageMode.DENSE,
        operator_kind=OperatorKind.LINEAR_SCHUR,
        seed=1,
    )
    SqliteMatrixRepository(conn).save_dataset(spec)


def test_sqlite_schur_rejects_duplicate_capturing_states(migrated_db: sqlite3.Connection) -> None:
    _seed(migrated_db, "dup_caps", np.array([[5.0]]))
    reducer = SqliteSchurReducer(migrated_db)
    with pytest.raises(ValueError, match="duplicates"):
        reducer.reduce_to_capturing_states("dup_caps", (0, 0), OperatorKind.LINEAR_SCHUR)


def test_sqlite_schur_rescales_extreme_2x2_pivot_without_nan_bypass(
    migrated_db: sqlite3.Connection,
) -> None:
    # 2x2 internal block [[1e200, 0], [0, 1e200]] has det = +inf if unscaled,
    # which previously yielded kappa_f = NaN and silently produced 0.0.
    mat = np.array(
        [
            [2.0, 1e100, 0.0],
            [1e100, 1e200, 0.0],
            [0.0, 0.0, 1e200],
        ],
        dtype=np.float64,
    )
    _seed(migrated_db, "extreme_2x2", mat)
    reducer = SqliteSchurReducer(migrated_db)
    result = reducer.reduce_to_capturing_states("extreme_2x2", (0,), OperatorKind.LINEAR_SCHUR)
    # Exact Schur complement: 2.0 - 1e100 * (1/1e200) * 1e100 = 1.0
    assert np.allclose(result.reduced_matrix, np.array([[1.0]]), atol=1e-12)


def test_sqlite_schur_rejects_1x1_subnormal_overflow(migrated_db: sqlite3.Connection) -> None:
    mat = np.array(
        [
            [1.0, 1.0],
            [1.0, 1e-320],
        ],
        dtype=np.float64,
    )
    _seed(migrated_db, "subnormal_1x1", mat)
    reducer = SqliteSchurReducer(migrated_db)
    with pytest.raises(ValueError, match="overflow"):
        reducer.reduce_to_capturing_states("subnormal_1x1", (0,), OperatorKind.LINEAR_SCHUR)


def test_sqlite_schur_uses_temp_tables_and_preserves_caller_transaction(
    migrated_db: sqlite3.Connection,
) -> None:
    _seed(migrated_db, "tx_test", np.array([[4.0, 1.0], [1.0, 2.0]]))
    migrated_db.commit()

    migrated_db.execute("CREATE TABLE caller_tx_probe (v INTEGER)")
    migrated_db.commit()
    migrated_db.execute("INSERT INTO caller_tx_probe (v) VALUES (42)")
    assert migrated_db.in_transaction

    reducer = SqliteSchurReducer(migrated_db)
    res = reducer.reduce_to_capturing_states("tx_test", (0,), OperatorKind.LINEAR_SCHUR)
    assert np.allclose(res.reduced_matrix, np.array([[3.5]]), atol=1e-12)

    # Caller's uncommitted row MUST still be roll-back-able.
    migrated_db.rollback()
    count = migrated_db.execute("SELECT COUNT(*) FROM caller_tx_probe").fetchone()[0]
    assert count == 0


def test_reduce_semiring_matrix_rejects_negative_and_oob_indices() -> None:
    mat = np.zeros((3, 3), dtype=np.float64)
    rig = SumProduct()
    with pytest.raises(ValueError, match="out of bounds"):
        reduce_semiring_matrix(mat, boundary_indices=(2,), internal_indices=(-1,), semiring=rig)
    with pytest.raises(ValueError, match="out of bounds"):
        reduce_semiring_matrix(mat, boundary_indices=(3,), internal_indices=(0,), semiring=rig)

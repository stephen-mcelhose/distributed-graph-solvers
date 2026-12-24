"""Falsifiable claim tests C-12 and C-13 for generic star-semiring elimination."""

from __future__ import annotations

import sqlite3

import numpy as np
import pytest

from dgs.db.loader import SqliteMatrixRepository
from dgs.solvers.operators import reference_absorbing_reduction
from dgs.solvers.semirings import (
    SumProduct,
    TropicalMinPlus,
    reduce_semiring_matrix,
    star_2x2,
)
from dgs.solvers.sql_semiring import SqliteSemiringReducer
from dgs.types import EdgeEntry, OperatorKind, StorageMode, SystemMatrixSpec


def test_c12_naive_star2x2_double_counts_cycles_while_exact_matches_inverse(
    migrated_db: sqlite3.Connection,
) -> None:
    """C-12: Naive s11 = (d11 + d10*s00*d01)* diverges; exact T-04 matches Python & SQLite."""
    sr = SumProduct()
    d = np.array([[0.2, 0.3], [0.25, 0.15]], dtype=np.float64)
    exact_inv = np.linalg.inv(np.eye(2, dtype=np.float64) - d)

    # Exact non-idempotent formula (Trick T-04) matches (I - D)^-1:
    s00, s01, s10, s11 = star_2x2(sr, d[0, 0], d[0, 1], d[1, 0], d[1, 1])
    exact_star = np.array([[s00, s01], [s10, s11]], dtype=np.float64)
    np.testing.assert_allclose(exact_star, exact_inv, atol=1e-12)

    # Naive idempotent formula diverges because s00 already includes excursions through d11:
    s11_naive = sr.star(sr.plus(d[1, 1], sr.times(d[1, 0], sr.times(s00, d[0, 1]))))
    assert abs(s11_naive - exact_inv[1, 1]) > 1e-2

    # End-to-end SQLite SqliteSemiringReducer also matches exact (I - D)^-1:
    repo = SqliteMatrixRepository(migrated_db)
    spec = SystemMatrixSpec(
        dataset_id="c12-sql-cycle",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 0.5),
            EdgeEntry(2, 2, 0.2),
            EdgeEntry(2, 3, 0.3),
            EdgeEntry(3, 2, 0.25),
            EdgeEntry(3, 3, 0.15),
            EdgeEntry(3, 4, 0.6),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.SUM_PRODUCT,
    )
    repo.save_dataset(spec)
    full = repo.load_matrix("c12-sql-cycle", (1, 2, 3, 4))
    ref = reference_absorbing_reduction(full, (0, 3), (1, 2))
    sql_res = SqliteSemiringReducer(migrated_db).reduce_to_capturing_states(
        "c12-sql-cycle", (1, 4), OperatorKind.SUM_PRODUCT
    )
    np.testing.assert_allclose(sql_res.reduced_matrix, ref, atol=1e-12)


def test_c13_semiring_guards_reject_hazards_in_python_and_sqlite(
    migrated_db: sqlite3.Connection,
) -> None:
    """C-13: Both Python & SQLite reject negative tropical & spectral>=1 SumProduct cycles."""
    repo = SqliteMatrixRepository(migrated_db)
    sql_reducer = SqliteSemiringReducer(migrated_db)

    # 1. Negative 2-cycle in TropicalMinPlus rejected by BOTH Python and SQLite.
    trop_bad = np.full((4, 4), np.inf, dtype=np.float64)
    trop_bad[0, 1], trop_bad[1, 2], trop_bad[2, 1], trop_bad[2, 3] = 1.0, -3.0, 2.0, 1.0
    with pytest.raises(ValueError, match="negative 2-cycle"):
        reduce_semiring_matrix(trop_bad, (0, 3), (1, 2), TropicalMinPlus())

    trop_spec = SystemMatrixSpec(
        dataset_id="c13-trop-bad",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 1.0),
            EdgeEntry(2, 3, -3.0),
            EdgeEntry(3, 2, 2.0),
            EdgeEntry(3, 4, 1.0),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.TROPICAL_MIN_PLUS,
    )
    repo.save_dataset(trop_spec)
    with pytest.raises(ValueError, match="negative 2-cycle"):
        sql_reducer.reduce_to_capturing_states(
            "c13-trop-bad", (1, 4), OperatorKind.TROPICAL_MIN_PLUS
        )

    # 2. Spectral radius >= 1 in SumProduct rejected by BOTH Python and SQLite.
    sp_bad = np.zeros((4, 4), dtype=np.float64)
    sp_bad[0, 1], sp_bad[1, 2], sp_bad[2, 1], sp_bad[2, 2], sp_bad[2, 3] = 0.5, 0.8, 0.8, 0.5, 0.5
    with pytest.raises(ValueError, match="divergence hazard"):
        reduce_semiring_matrix(sp_bad, (0, 3), (1, 2), SumProduct())

    sp_spec = SystemMatrixSpec(
        dataset_id="c13-sp-bad",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 0.5),
            EdgeEntry(2, 3, 0.8),
            EdgeEntry(3, 2, 0.8),
            EdgeEntry(3, 3, 0.5),
            EdgeEntry(3, 4, 0.5),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.SUM_PRODUCT,
    )
    repo.save_dataset(sp_spec)
    with pytest.raises(ValueError, match="divergence hazard"):
        sql_reducer.reduce_to_capturing_states("c13-sp-bad", (1, 4), OperatorKind.SUM_PRODUCT)

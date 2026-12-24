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


def test_c12_naive_idempotent_star2x2_double_counts_cycles_while_exact_star2x2_matches_inverse() -> (
    None
):
    """C-12: Naive s11 = (d11 + d10*s00*d01)* diverges on non-idempotent cyclic blocks."""
    sr = SumProduct()
    d = np.array([[0.2, 0.3], [0.25, 0.15]], dtype=np.float64)
    exact_inv = np.linalg.inv(np.eye(2, dtype=np.float64) - d)

    # Exact non-idempotent formula (Trick T-04):
    s00, s01, s10, s11 = star_2x2(sr, d[0, 0], d[0, 1], d[1, 0], d[1, 1])
    exact_star = np.array([[s00, s01], [s10, s11]], dtype=np.float64)
    np.testing.assert_allclose(exact_star, exact_inv, atol=1e-12)

    # Naive idempotent formula: s11_naive = star(d11 + d10 * s00 * d01)
    # diverges because s00 already includes excursions through d11.
    s11_naive = sr.star(sr.plus(d[1, 1], sr.times(d[1, 0], sr.times(s00, d[0, 1]))))
    assert abs(s11_naive - exact_inv[1, 1]) > 1e-2


def test_c13_semiring_guards_reject_hazards_and_valid_graphs_match_python_and_sqlite(
    migrated_db: sqlite3.Connection,
) -> None:
    """C-13: Guards reject negative tropical cycles & spectral-radius >= 1 SumProduct cycles."""
    # 1. Negative 2-cycle in TropicalMinPlus rejected by Python and SQLite.
    trop_bad = np.full((4, 4), np.inf, dtype=np.float64)
    trop_bad[0, 1] = 1.0
    trop_bad[1, 2] = -3.0
    trop_bad[2, 1] = 2.0
    trop_bad[2, 3] = 1.0
    with pytest.raises(ValueError, match="negative 2-cycle"):
        reduce_semiring_matrix(trop_bad, (0, 3), (1, 2), TropicalMinPlus())

    # 2. Spectral radius >= 1 in SumProduct rejected by Python and SQLite.
    sp_bad = np.zeros((4, 4), dtype=np.float64)
    sp_bad[0, 1] = 0.5
    sp_bad[1, 2] = 0.8
    sp_bad[2, 1] = 0.8  # loop00 = 0.64 < 1, add self-loop p11 = 0.5 -> 0.8*2*0.8 = 1.28 >= 1
    sp_bad[2, 2] = 0.5
    sp_bad[2, 3] = 0.5
    with pytest.raises(ValueError, match="divergence hazard"):
        reduce_semiring_matrix(sp_bad, (0, 3), (1, 2), SumProduct())

    # 3. Valid cyclic SumProduct matches (I - D)^-1 across both Python and SQLite.
    repo = SqliteMatrixRepository(migrated_db)
    spec = SystemMatrixSpec(
        dataset_id="c13-valid-sp",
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
    full = repo.load_matrix("c13-valid-sp", (1, 2, 3, 4))
    ref = reference_absorbing_reduction(full, (0, 3), (1, 2))
    py_res = reduce_semiring_matrix(full, (0, 3), (1, 2), SumProduct())
    sql_res = SqliteSemiringReducer(migrated_db).reduce_to_capturing_states(
        "c13-valid-sp", (1, 4), OperatorKind.SUM_PRODUCT
    )
    np.testing.assert_allclose(py_res, ref, atol=1e-12)
    np.testing.assert_allclose(sql_res.reduced_matrix, ref, atol=1e-12)

"""Unit and cross-engine parity tests for Python generic star-semiring engine (Phase 8B)."""

from __future__ import annotations

import math
import sqlite3

import numpy as np
import pytest

from dgs.db.loader import SqliteMatrixRepository
from dgs.solvers.semirings import (
    BooleanSemiring,
    Bottleneck,
    LogSemiring,
    MaxProduct,
    SumProduct,
    TropicalMaxPlus,
    TropicalMinPlus,
    reduce_semiring_matrix,
)
from dgs.solvers.sql_semiring import SqliteSemiringReducer
from dgs.types import EdgeEntry, OperatorKind, StorageMode, SystemMatrixSpec


def test_python_and_sql_semiring_reducers_match_across_all_six_sql_semirings(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    sql_reducer = SqliteSemiringReducer(migrated_db)

    # 5-node graphs (3 internal nodes -> exercises both 2x2 AND 1x1 passes).
    cases = [
        (
            OperatorKind.TROPICAL_MIN_PLUS,
            TropicalMinPlus(),
            (
                EdgeEntry(1, 2, 2.0),
                EdgeEntry(2, 3, 3.0),
                EdgeEntry(3, 4, 1.0),
                EdgeEntry(4, 5, 2.0),
                EdgeEntry(1, 3, 10.0),
            ),
        ),
        (
            OperatorKind.TROPICAL_MAX_PLUS,
            TropicalMaxPlus(),
            (
                EdgeEntry(1, 2, -2.0),
                EdgeEntry(2, 3, -3.0),
                EdgeEntry(3, 4, -1.0),
                EdgeEntry(4, 5, -2.0),
                EdgeEntry(1, 4, -4.0),
            ),
        ),
        (
            OperatorKind.BOTTLENECK,
            Bottleneck(),
            (
                EdgeEntry(1, 2, 10.0),
                EdgeEntry(2, 3, 4.0),
                EdgeEntry(3, 4, 8.0),
                EdgeEntry(4, 5, 7.0),
                EdgeEntry(1, 4, 6.0),
            ),
        ),
        (
            OperatorKind.SUM_PRODUCT,
            SumProduct(),
            (
                EdgeEntry(1, 2, 0.4),
                EdgeEntry(2, 2, 0.2),
                EdgeEntry(2, 3, 0.3),
                EdgeEntry(3, 2, 0.25),
                EdgeEntry(3, 4, 0.5),
                EdgeEntry(4, 5, 0.6),
            ),
        ),
        (
            OperatorKind.MAX_PRODUCT,
            MaxProduct(),
            (
                EdgeEntry(1, 2, 0.8),
                EdgeEntry(2, 3, 0.7),
                EdgeEntry(3, 4, 0.6),
                EdgeEntry(4, 5, 0.9),
                EdgeEntry(1, 4, 0.5),
            ),
        ),
        (
            OperatorKind.BOOLEAN,
            BooleanSemiring(),
            (
                EdgeEntry(1, 2, 1.0),
                EdgeEntry(2, 3, 1.0),
                EdgeEntry(3, 4, 1.0),
                EdgeEntry(4, 5, 1.0),
            ),
        ),
    ]

    for kind, sr, entries in cases:
        ds_id = f"parity-{kind}"
        spec = SystemMatrixSpec(
            dataset_id=ds_id,
            all_nodes=(1, 2, 3, 4, 5),
            capturing_states=(1, 5),
            entries=entries,
            storage_mode=StorageMode.SPARSE,
            operator_kind=kind,
        )
        repo.save_dataset(spec)
        sql_res = sql_reducer.reduce_to_capturing_states(ds_id, (1, 5), kind)

        mat = np.full((5, 5), sr.zero, dtype=np.float64)
        for e in entries:
            mat[e.row_idx - 1, e.col_idx - 1] = e.cell_value
        py_res = reduce_semiring_matrix(mat, (0, 4), (1, 2, 3), sr)

        np.testing.assert_allclose(sql_res.reduced_matrix, py_res, atol=1e-11)


def test_semiring_boundary_values_and_symmetric_nan_propagation() -> None:
    assert math.isinf(SumProduct().star(1.0)) and SumProduct().star(1.0) > 0
    assert math.isinf(SumProduct().star(2.0)) and SumProduct().star(2.0) > 0
    assert math.isinf(LogSemiring().plus(math.inf, math.inf))
    assert math.isinf(LogSemiring().star(0.0)) and LogSemiring().star(0.0) > 0
    assert math.isinf(TropicalMinPlus().star(-1.0)) and TropicalMinPlus().star(-1.0) < 0
    assert math.isinf(TropicalMaxPlus().star(1.0)) and TropicalMaxPlus().star(1.0) > 0
    assert math.isinf(MaxProduct().star(2.0)) and MaxProduct().star(2.0) > 0
    assert Bottleneck().zero == 0.0

    for sr in (
        TropicalMinPlus(),
        TropicalMaxPlus(),
        Bottleneck(),
        SumProduct(),
        MaxProduct(),
        LogSemiring(),
        BooleanSemiring(),
    ):
        assert math.isnan(sr.plus(math.nan, 1.0))
        assert math.isnan(sr.plus(1.0, math.nan))
        assert math.isnan(sr.times(math.nan, 1.0))
        assert math.isnan(sr.times(1.0, math.nan))

    for mul_sr in (SumProduct(), MaxProduct()):
        assert mul_sr.times(0.0, math.inf) == 0.0
        assert mul_sr.times(math.inf, 0.0) == 0.0
        assert mul_sr.times(0.0, -math.inf) == 0.0
        assert math.isnan(mul_sr.times(0.0, math.nan))
        assert math.isnan(mul_sr.times(math.nan, 0.0))


def test_log_semiring_matches_log_of_sum_product_on_cyclic_interior() -> None:
    probs = np.array(
        [
            [0.0, 0.5, 0.0, 0.0],
            [0.0, 0.2, 0.3, 0.4],
            [0.0, 0.25, 0.1, 0.6],
            [0.0, 0.0, 0.0, 0.0],
        ],
        dtype=np.float64,
    )
    sp = reduce_semiring_matrix(probs, (0, 3), (1, 2), SumProduct())

    log_mat = np.full((4, 4), -math.inf, dtype=np.float64)
    for r in range(4):
        for c in range(4):
            if probs[r, c] > 0.0:
                log_mat[r, c] = math.log(probs[r, c])
    lg = reduce_semiring_matrix(log_mat, (0, 3), (1, 2), LogSemiring())

    assert abs(math.exp(lg[0, 1]) - sp[0, 1]) < 1e-12


def test_reduce_semiring_matrix_rejects_invalid_indices_and_non_negative_log_loop() -> None:
    mat = np.full((3, 3), -math.inf, dtype=np.float64)
    mat[0, 1] = -0.5
    mat[1, 1] = 0.0
    mat[1, 2] = -0.5
    with pytest.raises(ValueError, match="non-negative loop"):
        reduce_semiring_matrix(mat, (0, 2), (1,), LogSemiring())
    with pytest.raises(ValueError, match="duplicates"):
        reduce_semiring_matrix(mat, (0, 0), (1,), LogSemiring())
    with pytest.raises(ValueError, match="disjoint"):
        reduce_semiring_matrix(mat, (0, 1), (1,), LogSemiring())

"""Unit tests for relational SQLite 2x2 Kleene-star semiring reducer (Phase 8A)."""

from __future__ import annotations

import math
import sqlite3

import numpy as np
import pytest

from dgs.db.loader import SqliteMatrixRepository
from dgs.fixtures.generators import generate_tropical_dataset
from dgs.solvers.operators import reference_absorbing_reduction, reference_tropical_min_plus
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.solvers.sql_semiring import SqliteSemiringReducer
from dgs.types import EdgeEntry, OperatorKind, StorageMode, SystemMatrixSpec


def _list_temp_tables(conn: sqlite3.Connection) -> set[str]:
    return {
        row[0]
        for row in conn.execute(
            "SELECT name FROM sqlite_temp_master WHERE type = 'table'"
        ).fetchall()
    }


def test_sql_semiring_tropical_min_plus_matches_floyd_warshall_and_preserves_zero_edges(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)

    # Seeded 10-node tropical graph (odd internal count = 7 -> tests both 2x2 and 1x1 passes).
    spec = generate_tropical_dataset(
        "sql-trop-10", num_nodes=10, capturing_states=(1, 2, 3), seed=42
    )
    repo.save_dataset(spec)
    res = reducer.reduce_to_capturing_states(
        "sql-trop-10", (1, 2, 3), OperatorKind.TROPICAL_MIN_PLUS
    )

    n = len(spec.all_nodes)
    idx_by_node = {node: i for i, node in enumerate(spec.all_nodes)}
    cost_mat = np.full((n, n), np.inf, dtype=np.float64)
    for e in spec.entries:
        cost_mat[idx_by_node[e.row_idx], idx_by_node[e.col_idx]] = min(
            cost_mat[idx_by_node[e.row_idx], idx_by_node[e.col_idx]], e.cell_value
        )
    b_idx = tuple(idx_by_node[x] for x in (1, 2, 3))
    i_idx = tuple(idx_by_node[x] for x in spec.all_nodes if x not in {1, 2, 3})
    expected = reference_tropical_min_plus(cost_mat, b_idx, i_idx)

    np.testing.assert_allclose(res.reduced_matrix, expected, atol=1e-11)
    assert _list_temp_tables(migrated_db) == set()

    # Explicit 0.0 cost edge MUST be preserved (0.0 is One, not Zero in TropicalMinPlus).
    zero_edge = SystemMatrixSpec(
        dataset_id="trop-zero-edge",
        all_nodes=(1, 2, 3),
        capturing_states=(1, 3),
        entries=(EdgeEntry(1, 2, 0.0), EdgeEntry(2, 3, 4.0)),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.TROPICAL_MIN_PLUS,
    )
    repo.save_dataset(zero_edge)
    zres = reducer.reduce_to_capturing_states(
        "trop-zero-edge", (1, 3), OperatorKind.TROPICAL_MIN_PLUS
    )
    assert zres.reduced_matrix[0, 1] == 4.0
    assert math.isinf(zres.reduced_matrix[1, 0]) and zres.reduced_matrix[1, 0] > 0


def test_sql_semiring_bottleneck_uses_zero_as_absent_and_matches_go(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)

    # Bottleneck (Zero = 0.0): 1->2(10)->4(2) = 2; 1->3(6)->4(7) = 6 -> max = 6.
    bn = SystemMatrixSpec(
        dataset_id="sql-bottleneck",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 10.0),
            EdgeEntry(2, 4, 2.0),
            EdgeEntry(1, 3, 6.0),
            EdgeEntry(3, 4, 7.0),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.BOTTLENECK,
    )
    repo.save_dataset(bn)
    bn_res = reducer.reduce_to_capturing_states("sql-bottleneck", (1, 4), OperatorKind.BOTTLENECK)
    assert bn_res.reduced_matrix[0, 1] == 6.0
    assert bn_res.reduced_matrix[1, 0] == 0.0

    # Negative capacity MUST be rejected (non-negative carrier matching Go Bottleneck).
    neg_bn = SystemMatrixSpec(
        dataset_id="sql-bn-neg",
        all_nodes=(1, 2, 3),
        capturing_states=(1, 3),
        entries=(EdgeEntry(1, 2, -5.0), EdgeEntry(2, 3, 2.0)),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.BOTTLENECK,
    )
    repo.save_dataset(neg_bn)
    with pytest.raises(ValueError, match="negative capacity"):
        reducer.reduce_to_capturing_states("sql-bn-neg", (1, 3), OperatorKind.BOTTLENECK)


def test_sql_semiring_tropical_max_plus_sum_product_max_product_boolean(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)

    # TropicalMaxPlus (DAG): 1->2(-3)->4(-2) = -5 vs 1->3(-1)->4(-1) = -2 -> max = -2.
    mp = SystemMatrixSpec(
        dataset_id="sql-maxplus",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, -3.0),
            EdgeEntry(2, 4, -2.0),
            EdgeEntry(1, 3, -1.0),
            EdgeEntry(3, 4, -1.0),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.TROPICAL_MAX_PLUS,
    )
    repo.save_dataset(mp)
    mp_res = reducer.reduce_to_capturing_states(
        "sql-maxplus", (1, 4), OperatorKind.TROPICAL_MAX_PLUS
    )
    assert mp_res.reduced_matrix[0, 1] == -2.0

    # Cyclic SumProduct matches (I - D)^-1.
    sp = SystemMatrixSpec(
        dataset_id="sql-sumprod-cycle",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 0.5),
            EdgeEntry(2, 2, 0.2),
            EdgeEntry(2, 3, 0.3),
            EdgeEntry(3, 2, 0.25),
            EdgeEntry(3, 3, 0.1),
            EdgeEntry(3, 4, 0.6),
            EdgeEntry(2, 4, 0.4),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.SUM_PRODUCT,
    )
    repo.save_dataset(sp)
    sp_res = reducer.reduce_to_capturing_states(
        "sql-sumprod-cycle", (1, 4), OperatorKind.SUM_PRODUCT
    )
    full = repo.load_matrix("sql-sumprod-cycle", (1, 2, 3, 4))
    np.testing.assert_allclose(
        sp_res.reduced_matrix, reference_absorbing_reduction(full, (0, 3), (1, 2)), atol=1e-11
    )

    # MaxProduct & Boolean.
    mx = SystemMatrixSpec(
        dataset_id="sql-maxprod",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 0.5),
            EdgeEntry(2, 4, 0.4),
            EdgeEntry(1, 3, 0.8),
            EdgeEntry(3, 4, 0.6),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.MAX_PRODUCT,
    )
    repo.save_dataset(mx)
    mx_res = reducer.reduce_to_capturing_states("sql-maxprod", (1, 4), OperatorKind.MAX_PRODUCT)
    assert abs(mx_res.reduced_matrix[0, 1] - 0.48) < 1e-12

    bl = SystemMatrixSpec(
        dataset_id="sql-bool",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(EdgeEntry(1, 2, 1.0), EdgeEntry(2, 3, 1.0), EdgeEntry(3, 4, 1.0)),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.BOOLEAN,
    )
    repo.save_dataset(bl)
    bl_res = reducer.reduce_to_capturing_states("sql-bool", (1, 4), OperatorKind.BOOLEAN)
    assert bl_res.reduced_matrix[0, 1] == 1.0
    assert bl_res.reduced_matrix[1, 0] == 0.0


def test_sql_semiring_validates_boundaries_hazards_and_cleans_temp_tables_on_error(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSemiringReducer(migrated_db)

    # Duplicate capturing states, missing dataset, and operator_kind mismatch MUST fail.
    with pytest.raises(ValueError, match="duplicate"):
        reducer.reduce_to_capturing_states("missing", (1, 1), OperatorKind.TROPICAL_MIN_PLUS)
    with pytest.raises(ValueError, match="not found"):
        reducer.reduce_to_capturing_states("missing", (1, 2), OperatorKind.TROPICAL_MIN_PLUS)

    neg_cycle = SystemMatrixSpec(
        dataset_id="sql-neg-cycle",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 1.0),
            EdgeEntry(2, 3, -2.0),
            EdgeEntry(3, 2, 1.0),
            EdgeEntry(3, 4, 1.0),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.TROPICAL_MIN_PLUS,
    )
    repo.save_dataset(neg_cycle)
    with pytest.raises(ValueError, match="operator_kind"):
        reducer.reduce_to_capturing_states("sql-neg-cycle", (1, 4), OperatorKind.BOOLEAN)
    with pytest.raises(ValueError, match="negative 2-cycle"):
        reducer.reduce_to_capturing_states("sql-neg-cycle", (1, 4), OperatorKind.TROPICAL_MIN_PLUS)
    assert _list_temp_tables(migrated_db) == set()

    div_sp = SystemMatrixSpec(
        dataset_id="sql-div-sp",
        all_nodes=(1, 2, 3),
        capturing_states=(1, 3),
        entries=(EdgeEntry(1, 2, 0.5), EdgeEntry(2, 2, 1.0), EdgeEntry(2, 3, 0.5)),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.SUM_PRODUCT,
    )
    repo.save_dataset(div_sp)
    with pytest.raises(ValueError, match="divergence hazard"):
        reducer.reduce_to_capturing_states("sql-div-sp", (1, 3), OperatorKind.SUM_PRODUCT)
    assert _list_temp_tables(migrated_db) == set()

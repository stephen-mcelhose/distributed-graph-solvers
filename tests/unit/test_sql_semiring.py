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


def _list_tables(conn: sqlite3.Connection) -> set[str]:
    return {
        row[0]
        for row in conn.execute("SELECT name FROM sqlite_master WHERE type = 'table'").fetchall()
    }


def test_sql_semiring_tropical_min_plus_matches_floyd_warshall_and_preserves_zero_edges(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)
    tables_before = _list_tables(migrated_db)

    # Seeded 10-node tropical graph (even internal count = 7 -> tests both 2x2 and 1x1 passes).
    spec = generate_tropical_dataset("sql-trop-10", num_nodes=10, capturing_states=(1, 2, 3), seed=42)
    repo.save_dataset(spec)
    res = reducer.reduce_to_capturing_states("sql-trop-10", (1, 2, 3), OperatorKind.TROPICAL_MIN_PLUS)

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
    assert _list_tables(migrated_db) == tables_before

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
    zres = reducer.reduce_to_capturing_states("trop-zero-edge", (1, 3), OperatorKind.TROPICAL_MIN_PLUS)
    assert zres.reduced_matrix[0, 1] == 4.0
    assert math.isinf(zres.reduced_matrix[1, 0]) and zres.reduced_matrix[1, 0] > 0


def test_sql_semiring_bottleneck_and_tropical_max_plus(migrated_db: sqlite3.Connection) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSemiringReducer(migrated_db)

    # Bottleneck: 1 -> 2 (cap 10) -> 4 (cap 2) = 2; 1 -> 3 (cap 6) -> 4 (cap 7) = 6 -> max = 6.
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
    assert math.isinf(bn_res.reduced_matrix[1, 0]) and bn_res.reduced_matrix[1, 0] < 0

    # TropicalMaxPlus (DAG): 1 -> 2 (-3) -> 4 (-2) = -5 vs 1 -> 3 (-1) -> 4 (-1) = -2 -> max = -2.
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
    mp_res = reducer.reduce_to_capturing_states("sql-maxplus", (1, 4), OperatorKind.TROPICAL_MAX_PLUS)
    assert mp_res.reduced_matrix[0, 1] == -2.0


def test_sql_semiring_sum_product_matches_linear_fundamental_matrix_on_cycles(
    migrated_db: sqlite3.Connection,
) -> None:
    """Verifies non-idempotent Star2x2 in SQLite against exact (I - D)^-1."""
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSemiringReducer(migrated_db)

    # Cyclic 2-node interior block {2, 3} between capturing states {1, 4}.
    entries = (
        EdgeEntry(1, 2, 0.5),
        EdgeEntry(2, 2, 0.2),
        EdgeEntry(2, 3, 0.3),
        EdgeEntry(3, 2, 0.25),
        EdgeEntry(3, 3, 0.1),
        EdgeEntry(3, 4, 0.6),
        EdgeEntry(2, 4, 0.4),
    )
    spec = SystemMatrixSpec(
        dataset_id="sql-sumprod-cycle",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=entries,
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.SUM_PRODUCT,
    )
    repo.save_dataset(spec)
    res = reducer.reduce_to_capturing_states("sql-sumprod-cycle", (1, 4), OperatorKind.SUM_PRODUCT)

    full = repo.load_matrix("sql-sumprod-cycle", (1, 2, 3, 4))
    expected = reference_absorbing_reduction(full, (0, 3), (1, 2))
    np.testing.assert_allclose(res.reduced_matrix, expected, atol=1e-11)


def test_sql_semiring_max_product_and_boolean(migrated_db: sqlite3.Connection) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSemiringReducer(migrated_db)

    mp = SystemMatrixSpec(
        dataset_id="sql-maxprod",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(
            EdgeEntry(1, 2, 0.5),
            EdgeEntry(2, 4, 0.4),  # 0.20
            EdgeEntry(1, 3, 0.8),
            EdgeEntry(3, 4, 0.6),  # 0.48
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.MAX_PRODUCT,
    )
    repo.save_dataset(mp)
    res = reducer.reduce_to_capturing_states("sql-maxprod", (1, 4), OperatorKind.MAX_PRODUCT)
    assert abs(res.reduced_matrix[0, 1] - 0.48) < 1e-12

    bl = SystemMatrixSpec(
        dataset_id="sql-bool",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 4),
        entries=(EdgeEntry(1, 2, 1.0), EdgeEntry(2, 3, 1.0), EdgeEntry(3, 4, 1.0)),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.BOOLEAN,
    )
    repo.save_dataset(bl)
    bres = reducer.reduce_to_capturing_states("sql-bool", (1, 4), OperatorKind.BOOLEAN)
    assert bres.reduced_matrix[0, 1] == 1.0
    assert bres.reduced_matrix[1, 0] == 0.0


def test_sql_semiring_rejects_divergence_and_negative_cycle_hazards(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSemiringReducer(migrated_db)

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
    with pytest.raises(ValueError, match="negative 2-cycle"):
        reducer.reduce_to_capturing_states("sql-neg-cycle", (1, 4), OperatorKind.TROPICAL_MIN_PLUS)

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

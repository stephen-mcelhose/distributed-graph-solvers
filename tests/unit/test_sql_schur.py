"""TDD unit tests for clean-room SqliteSchurReducer (Layer 3)."""

from __future__ import annotations

import sqlite3

import numpy as np
import pytest

from dgs.db.loader import SqliteMatrixRepository
from dgs.fixtures.generators import (
    generate_dag_dataset,
    generate_dense_spd_dataset,
    generate_markov_chain_dataset,
    generate_sparse_fill_in_dataset,
)
from dgs.solvers.operators import reference_absorbing_reduction, reference_linear_schur
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.types import EdgeEntry, OperatorKind, StorageMode, SystemMatrixSpec


def _spec_reference(
    repo: SqliteMatrixRepository,
    spec: SystemMatrixSpec,
    capturing_states: tuple[int, ...],
) -> np.ndarray:
    full = repo.load_matrix(spec.dataset_id, spec.all_nodes)
    idx_by_node = {n: i for i, n in enumerate(spec.all_nodes)}
    b_idx = tuple(idx_by_node[n] for n in capturing_states)
    cap_set = set(capturing_states)
    i_idx = tuple(idx_by_node[n] for n in spec.all_nodes if n not in cap_set)
    if spec.operator_kind is OperatorKind.LINEAR_SCHUR:
        return reference_linear_schur(full, b_idx, i_idx)
    return reference_absorbing_reduction(full, b_idx, i_idx)


def _list_tables(conn: sqlite3.Connection) -> set[str]:
    return {
        row[0]
        for row in conn.execute("SELECT name FROM sqlite_master WHERE type = 'table'").fetchall()
    }


def test_sql_reducer_handles_dense_spd_even_and_odd_internal_counts(
    migrated_db: sqlite3.Connection,
) -> None:
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)
    tables_before = _list_tables(migrated_db)

    for num_nodes, cap in [(7, (1, 2, 3, 4, 5)), (8, (1, 2, 3, 4, 5)), (10, (1, 2, 3, 4))]:
        spec = generate_dense_spd_dataset(f"dense-{num_nodes}", num_nodes, cap, seed=40 + num_nodes)
        repo.save_dataset(spec)

        result = reducer.reduce_to_capturing_states(spec.dataset_id, cap, OperatorKind.LINEAR_SCHUR)
        expected = _spec_reference(repo, spec, cap)

        assert result.capturing_states == cap
        assert result.reduced_matrix.shape == (len(cap), len(cap))
        np.testing.assert_allclose(result.reduced_matrix, expected, atol=1e-11)

    # Zero intermediate step tables leaked
    assert _list_tables(migrated_db) == tables_before


def test_sql_reducer_preserves_sparse_fill_in_and_absent_pivot_zeros(
    migrated_db: sqlite3.Connection,
) -> None:
    """Resolves C-01 (fill-in preserved) and C-02 (absent pivot entries treated as 0.0)."""
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)

    spec = generate_sparse_fill_in_dataset(
        "sparse-10", num_nodes=10, capturing_states=(1, 2, 3), density=0.15, seed=42
    )
    repo.save_dataset(spec)

    result = reducer.reduce_to_capturing_states("sparse-10", (1, 2, 3), OperatorKind.LINEAR_SCHUR)
    expected = _spec_reference(repo, spec, (1, 2, 3))

    # Confirm genuine fill-in was created where A[0,1] was 0.0
    assert abs(result.reduced_matrix[0, 1]) > 1e-6
    np.testing.assert_allclose(result.reduced_matrix, expected, atol=1e-11)


def test_sql_reducer_respects_unsorted_capturing_states_order(
    migrated_db: sqlite3.Connection,
) -> None:
    """Resolves C-05."""
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)

    cap = (5, 1, 3)
    spec = generate_dense_spd_dataset("unsorted-7", num_nodes=7, capturing_states=cap, seed=19)
    repo.save_dataset(spec)

    result = reducer.reduce_to_capturing_states("unsorted-7", cap, OperatorKind.LINEAR_SCHUR)
    expected = _spec_reference(repo, spec, cap)

    assert result.capturing_states == cap
    np.testing.assert_allclose(result.reduced_matrix, expected, atol=1e-11)


def test_sql_reducer_handles_dag_and_markov_via_i_minus_m_shift(
    migrated_db: sqlite3.Connection,
) -> None:
    """Resolves C-07 using Trick T-02 (I - M pre/post shift over the same SQL Schur engine)."""
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)

    dag = generate_dag_dataset("dag-7", num_nodes=7, capturing_states=(1, 7), seed=11)
    repo.save_dataset(dag)
    dag_res = reducer.reduce_to_capturing_states("dag-7", (1, 7), OperatorKind.DAG_PATH)
    np.testing.assert_allclose(
        dag_res.reduced_matrix, _spec_reference(repo, dag, (1, 7)), atol=1e-11
    )

    markov = generate_markov_chain_dataset(
        "markov-8", num_nodes=8, capturing_states=(1, 2), seed=23
    )
    repo.save_dataset(markov)
    mk_res = reducer.reduce_to_capturing_states("markov-8", (1, 2), OperatorKind.MARKOV_ABSORBING)
    np.testing.assert_allclose(
        mk_res.reduced_matrix, _spec_reference(repo, markov, (1, 2)), atol=1e-11
    )
    np.testing.assert_allclose(mk_res.reduced_matrix.sum(axis=1), np.ones(2), atol=1e-11)


def test_sql_reducer_uses_scale_invariant_frobenius_conditioning(
    migrated_db: sqlite3.Connection,
) -> None:
    """Resolves C-06 using Trick T-01: accepts 1e-6*I_2, rejects kappa_F > max_condition_number."""
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db, max_condition_number=1e12)

    # Small-scale well-conditioned internal block (1e-6 * I_2) MUST succeed
    small_spec = SystemMatrixSpec(
        dataset_id="small-scale",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 2),
        entries=(
            EdgeEntry(1, 1, 1e-5),
            EdgeEntry(2, 2, 1e-5),
            EdgeEntry(1, 3, 1e-6),
            EdgeEntry(3, 2, 1e-6),
            EdgeEntry(3, 3, 1e-6),
            EdgeEntry(4, 4, 1e-6),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.LINEAR_SCHUR,
    )
    repo.save_dataset(small_spec)
    res = reducer.reduce_to_capturing_states("small-scale", (1, 2), OperatorKind.LINEAR_SCHUR)
    np.testing.assert_allclose(
        res.reduced_matrix, _spec_reference(repo, small_spec, (1, 2)), atol=1e-12
    )

    # Catastrophically ill-conditioned internal block (kappa > 1e14, |det| = 10) MUST raise
    ill_spec = SystemMatrixSpec(
        dataset_id="ill-cond",
        all_nodes=(1, 2, 3, 4),
        capturing_states=(1, 2),
        entries=(
            EdgeEntry(1, 1, 5.0),
            EdgeEntry(2, 2, 5.0),
            EdgeEntry(1, 3, 1.0),
            EdgeEntry(3, 2, 1.0),
            EdgeEntry(3, 3, 1e8),
            EdgeEntry(3, 4, 1e8),
            EdgeEntry(4, 3, 1e8),
            EdgeEntry(4, 4, 1e8 + 1e-7),
        ),
        storage_mode=StorageMode.SPARSE,
        operator_kind=OperatorKind.LINEAR_SCHUR,
    )
    repo.save_dataset(ill_spec)
    with pytest.raises(ValueError, match="ill-conditioned"):
        reducer.reduce_to_capturing_states("ill-cond", (1, 2), OperatorKind.LINEAR_SCHUR)

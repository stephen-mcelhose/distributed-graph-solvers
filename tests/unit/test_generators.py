"""Unit tests for deterministic graph and telemetry fixture generators."""

from __future__ import annotations

import numpy as np

from dgs.fixtures.generators import (
    generate_dag_dataset,
    generate_dense_spd_dataset,
    generate_markov_chain_dataset,
    generate_sparse_fill_in_dataset,
    generate_telemetry_events,
)
from dgs.types import OperatorKind, StorageMode, SystemMatrixSpec


def _to_dense(spec: SystemMatrixSpec) -> np.ndarray:
    idx = {n: i for i, n in enumerate(spec.all_nodes)}
    n = len(spec.all_nodes)
    mat = np.zeros((n, n), dtype=np.float64)
    for e in spec.entries:
        mat[idx[e.row_idx], idx[e.col_idx]] = e.cell_value
    return mat


def test_generate_dense_spd_is_deterministic_and_positive_definite() -> None:
    s1 = generate_dense_spd_dataset("spd-1", num_nodes=8, capturing_states=(1, 2, 3), seed=99)
    s2 = generate_dense_spd_dataset("spd-1", num_nodes=8, capturing_states=(1, 2, 3), seed=99)
    assert s1 == s2
    assert s1.storage_mode is StorageMode.DENSE
    assert s1.operator_kind is OperatorKind.LINEAR_SCHUR
    assert len(s1.entries) == 64

    mat = _to_dense(s1)
    np.testing.assert_allclose(mat, mat.T, atol=1e-12)
    eigvals = np.linalg.eigvalsh(mat)
    assert np.min(eigvals) > 0.5


def test_generate_sparse_fill_in_omits_zeros_and_creates_indirect_boundary_paths() -> None:
    spec = generate_sparse_fill_in_dataset(
        "sparse-1", num_nodes=10, capturing_states=(1, 2, 3), density=0.15, seed=42
    )
    assert spec.storage_mode is StorageMode.SPARSE
    assert all(e.cell_value != 0.0 for e in spec.entries)
    assert len(spec.entries) < 100

    mat = _to_dense(spec)
    # Boundary off-diagonals must be zero directly (so elimination induces genuine fill-in)
    assert mat[0, 1] == 0.0
    assert mat[1, 0] == 0.0
    # Must still be SPD for linear Schur validity
    assert np.min(np.linalg.eigvalsh(mat)) > 0.5


def test_generate_dag_dataset_is_strictly_upper_triangular() -> None:
    spec = generate_dag_dataset("dag-1", num_nodes=7, capturing_states=(1, 7), seed=11)
    assert spec.operator_kind is OperatorKind.DAG_PATH
    assert spec.storage_mode is StorageMode.SPARSE

    mat = _to_dense(spec)
    # Strictly upper triangular => zero diagonal and lower triangle (acyclic)
    np.testing.assert_allclose(np.tril(mat), 0.0)
    assert np.count_nonzero(np.triu(mat, k=1)) > 0


def test_generate_markov_chain_dataset_is_row_stochastic() -> None:
    spec = generate_markov_chain_dataset("markov-1", num_nodes=8, capturing_states=(1, 2), seed=23)
    assert spec.operator_kind is OperatorKind.MARKOV_ABSORBING

    mat = _to_dense(spec)
    assert np.all(mat >= 0.0)
    np.testing.assert_allclose(mat.sum(axis=1), np.ones(8), atol=1e-12)


def test_generate_telemetry_events_is_deterministic() -> None:
    e1 = generate_telemetry_events("stream-a", num_nodes=5, num_samples=10, seed=5)
    e2 = generate_telemetry_events("stream-a", num_nodes=5, num_samples=10, seed=5)
    assert e1 == e2
    assert len(e1) == 50
    assert {e.node_id for e in e1} == {1, 2, 3, 4, 5}

"""Falsifiable claim tests for C-06, C-07, and C-08 against the naive paper baseline.

These tests empirically verify (or falsify) each critique BEFORE applying any
rescue tricks from docs/math-toolbox.md.
"""

from __future__ import annotations

import numpy as np
import pytest

from dgs.fixtures.generators import generate_dag_dataset, generate_markov_chain_dataset
from dgs.solvers.operators import (
    DeterminantConditioningChecker,
    post_process_row_division,
    reference_absorbing_reduction,
    reference_linear_schur,
)
from dgs.types import SystemMatrixSpec


def _spec_to_dense(spec: SystemMatrixSpec) -> np.ndarray:
    idx = {n: i for i, n in enumerate(spec.all_nodes)}
    n = len(spec.all_nodes)
    mat = np.zeros((n, n), dtype=np.float64)
    for e in spec.entries:
        mat[idx[e.row_idx], idx[e.col_idx]] = e.cell_value
    return mat


def test_c06_det_guardrail_has_both_false_positive_and_false_negative() -> None:
    """C-06: |det(D)| > 1e-9 rejects kappa=1 small block and accepts kappa~4e15 block."""
    checker = DeterminantConditioningChecker(epsilon=1e-9)

    # 1. False positive: perfectly conditioned (kappa_2 = 1.0), rejected by |det| < 1e-9
    small_identity = np.eye(2, dtype=np.float64) * 1e-6
    rep_small = checker.evaluate_2x2((1, 2), small_identity)
    assert np.isclose(rep_small.condition_number, 1.0)
    assert rep_small.is_well_conditioned is False  # confirms false positive

    # 2. False negative: catastrophically ill-conditioned, accepted by |det| = 10 > 1e-9
    ill_cond = np.array([[1e8, 1e8], [1e8, 1e8 + 1e-7]], dtype=np.float64)
    rep_ill = checker.evaluate_2x2((3, 4), ill_cond)
    assert rep_ill.condition_number > 1e14
    assert rep_ill.is_well_conditioned is True  # confirms false negative


def test_c07_linear_schur_fails_on_dag_and_markov_while_i_minus_d_succeeds() -> None:
    """C-07: Naive A - B D^-1 C fails on DAGs (singular D) and Markov chains (non-stochastic)."""
    # 1. DAG: strictly upper triangular => D is singular (det = 0)
    dag = generate_dag_dataset("c07-dag", num_nodes=6, capturing_states=(1, 6), seed=11)
    dag_mat = _spec_to_dense(dag)
    boundary = (0, 5)
    internal = (1, 2, 3, 4)

    with pytest.raises(np.linalg.LinAlgError):
        reference_linear_schur(dag_mat, boundary, internal)

    # Absorbing / (I - D)^-1 formulation succeeds and yields exact positive path weight 1 -> 6
    dag_reduced = reference_absorbing_reduction(dag_mat, boundary, internal)
    assert dag_reduced[0, 1] > 0.0

    # 2. Markov chain: naive A - B D^-1 C violates stochasticity; A + B (I - D)^-1 C preserves it
    markov = generate_markov_chain_dataset(
        "c07-markov", num_nodes=8, capturing_states=(1, 2), seed=23
    )
    p = _spec_to_dense(markov)
    b_idx = (0, 1)
    i_idx = (2, 3, 4, 5, 6, 7)

    naive_s = reference_linear_schur(p, b_idx, i_idx)
    assert not np.allclose(naive_s.sum(axis=1), np.ones(2), atol=1e-6)

    exact_px = reference_absorbing_reduction(p, b_idx, i_idx)
    assert np.all(exact_px >= -1e-12)
    np.testing.assert_allclose(exact_px.sum(axis=1), np.ones(2), atol=1e-12)

    # 3. Post-processing row division: exact on leaky/substochastic chain, NOT exact if
    #    applied after eliminating raw unnormalized counts with non-uniform internal out-degrees.
    p_leaky = p.copy()
    p_leaky[2, :] *= 0.8  # 20% probability of terminating inside Y
    px_leaky = reference_absorbing_reduction(p_leaky, b_idx, i_idx)
    assert np.all(px_leaky.sum(axis=1) < 1.0)
    px_cond = post_process_row_division(px_leaky)
    np.testing.assert_allclose(px_cond.sum(axis=1), np.ones(2), atol=1e-12)


def test_c08_cross_subdomain_edge_breaks_independent_scatter_gather() -> None:
    """C-08: A single cross-subdomain edge D_12 != 0 causes local scatter-gather to diverge."""
    # X = {0, 1}, Y1 = {2, 3}, Y2 = {4, 5}
    mat = np.array(
        [
            [5.0, 0.0, 1.0, 0.0, 0.0, 0.0],
            [0.0, 5.0, 0.0, 0.0, 0.0, 1.0],
            [1.0, 0.0, 4.0, 0.5, 0.0, 0.0],
            [0.0, 0.0, 0.5, 4.0, 0.8, 0.0],  # cross-edge (3, 4) = 0.8 between Y1 and Y2
            [0.0, 0.0, 0.0, 0.8, 4.0, 0.5],  # cross-edge (4, 3) = 0.8
            [0.0, 1.0, 0.0, 0.0, 0.5, 4.0],
        ],
        dtype=np.float64,
    )
    a = mat[np.ix_([0, 1], [0, 1])]
    b1, c1, d1 = (
        mat[np.ix_([0, 1], [2, 3])],
        mat[np.ix_([2, 3], [0, 1])],
        mat[np.ix_([2, 3], [2, 3])],
    )
    b2, c2, d2 = (
        mat[np.ix_([0, 1], [4, 5])],
        mat[np.ix_([4, 5], [0, 1])],
        mat[np.ix_([4, 5], [4, 5])],
    )

    s_local = a - b1 @ np.linalg.inv(d1) @ c1 - b2 @ np.linalg.inv(d2) @ c2
    s_global = reference_linear_schur(mat, boundary_indices=(0, 1), internal_indices=(2, 3, 4, 5))

    max_err = float(np.max(np.abs(s_local - s_global)))
    assert max_err > 1e-11  # violates exactness threshold (observed ~8.41e-4 on 5-hop cross-edge)

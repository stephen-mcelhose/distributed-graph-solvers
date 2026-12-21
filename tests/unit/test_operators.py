"""Unit tests for baseline state-reduction operators and conditioning checker."""

from __future__ import annotations

import numpy as np

from dgs.solvers.operators import (
    DeterminantConditioningChecker,
    post_process_row_division,
    reference_absorbing_reduction,
    reference_linear_schur,
)


def test_reference_linear_schur_matches_hand_computed_4x4() -> None:
    # A = diag(4, 4), B = [[1, 0], [0, 0]], C = [[0, 1], [0, 0]], D = diag(2, 2)
    # S = A - B D^-1 C => S[0, 1] = -0.5
    mat = np.array(
        [
            [4.0, 0.0, 1.0, 0.0],
            [0.0, 4.0, 0.0, 0.0],
            [0.0, 1.0, 2.0, 0.0],
            [0.0, 0.0, 0.0, 2.0],
        ]
    )
    got = reference_linear_schur(mat, boundary_indices=(0, 1), internal_indices=(2, 3))
    want = np.array([[4.0, -0.5], [0.0, 4.0]])
    np.testing.assert_allclose(got, want, atol=1e-12)


def test_reference_absorbing_reduction_preserves_markov_stochasticity() -> None:
    # 3-state chain: X = {0, 1}, Y = {2}
    # From 2: 0.5 -> 0, 0.5 -> 1 (no self-loop)
    p = np.array(
        [
            [0.5, 0.0, 0.5],
            [0.0, 0.5, 0.5],
            [0.5, 0.5, 0.0],
        ]
    )
    got = reference_absorbing_reduction(p, boundary_indices=(0, 1), internal_indices=(2,))
    want = np.array([[0.75, 0.25], [0.25, 0.75]])
    np.testing.assert_allclose(got, want, atol=1e-12)
    np.testing.assert_allclose(got.sum(axis=1), np.ones(2), atol=1e-12)


def test_post_process_row_division_normalizes_nonzero_rows_and_preserves_zero_rows() -> None:
    mat = np.array([[2.0, 6.0], [0.0, 0.0]])
    got = post_process_row_division(mat)
    want = np.array([[0.25, 0.75], [0.0, 0.0]])
    np.testing.assert_allclose(got, want, atol=1e-12)


def test_determinant_checker_reports_det_and_true_condition_number() -> None:
    checker = DeterminantConditioningChecker(epsilon=1e-9)
    report = checker.evaluate_2x2((3, 4), np.array([[2.0, 0.0], [0.0, 2.0]]))
    assert report.pivot_nodes == (3, 4)
    assert report.determinant == 4.0
    assert np.isclose(report.condition_number, 1.0)
    assert report.is_well_conditioned is True

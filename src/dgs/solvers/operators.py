"""Baseline state-reduction operators and determinant conditioning checker.

Implements the paper's naive baseline first (no rescue tricks from docs/math-toolbox.md
activated yet) so C-06, C-07, and C-08 can be empirically verified/falsified.
"""

from __future__ import annotations

from typing import Protocol

import numpy as np

from dgs.types import ConditioningReport, FloatMatrix, NodeID


class PivotConditioningChecker(Protocol):
    def evaluate_2x2(
        self,
        pivot_nodes: tuple[NodeID, NodeID],
        pivot_block: FloatMatrix,
    ) -> ConditioningReport: ...


class PostProcessNormalizer(Protocol):
    """Post-processing division / normalization pass over a reduced boundary operator."""

    def normalize(self, reduced_matrix: FloatMatrix) -> FloatMatrix: ...


class DeterminantConditioningChecker:
    """Paper §6.1 baseline: checks |det(D)| > epsilon (scale-dependent)."""

    def __init__(self, epsilon: float = 1e-9) -> None:
        self._epsilon = epsilon

    def evaluate_2x2(
        self,
        pivot_nodes: tuple[NodeID, NodeID],
        pivot_block: FloatMatrix,
    ) -> ConditioningReport:
        if pivot_block.shape != (2, 2):
            raise ValueError(f"pivot_block must be 2x2, got {pivot_block.shape}")
        det = float(pivot_block[0, 0] * pivot_block[1, 1] - pivot_block[0, 1] * pivot_block[1, 0])
        cond = float(np.linalg.cond(pivot_block))
        return ConditioningReport(
            pivot_nodes=pivot_nodes,
            determinant=det,
            condition_number=cond,
            is_well_conditioned=abs(det) > self._epsilon,
        )


def reference_linear_schur(
    full_matrix: FloatMatrix,
    boundary_indices: tuple[int, ...],
    internal_indices: tuple[int, ...],
) -> FloatMatrix:
    """Reference A - B D^-1 C via LAPACK."""
    a = full_matrix[np.ix_(boundary_indices, boundary_indices)]
    if not internal_indices:
        return a.copy()
    b = full_matrix[np.ix_(boundary_indices, internal_indices)]
    c = full_matrix[np.ix_(internal_indices, boundary_indices)]
    d = full_matrix[np.ix_(internal_indices, internal_indices)]
    return np.asarray(a - b @ np.linalg.solve(d, c), dtype=np.float64)


def reference_absorbing_reduction(
    transition_matrix: FloatMatrix,
    boundary_indices: tuple[int, ...],
    internal_indices: tuple[int, ...],
) -> FloatMatrix:
    """Reference A + B (I - D)^-1 C for Markov / DAG state reduction."""
    a = transition_matrix[np.ix_(boundary_indices, boundary_indices)]
    if not internal_indices:
        return a.copy()
    b = transition_matrix[np.ix_(boundary_indices, internal_indices)]
    c = transition_matrix[np.ix_(internal_indices, boundary_indices)]
    d = transition_matrix[np.ix_(internal_indices, internal_indices)]
    eye = np.eye(len(internal_indices), dtype=np.float64)
    return np.asarray(a + b @ np.linalg.solve(eye - d, c), dtype=np.float64)


def reference_tropical_min_plus(
    cost_matrix: FloatMatrix,
    boundary_indices: tuple[int, ...],
    internal_indices: tuple[int, ...],
) -> FloatMatrix:
    """Experimental (min, +) Kleene-star reduction via Floyd-Warshall over internal nodes.

    Missing edges in cost_matrix must be +inf; 0.0 represents a zero-cost edge.
    Computes S = A min (B + D* + C) over all paths whose intermediate nodes lie in Y.
    """
    dist = np.asarray(cost_matrix, dtype=np.float64).copy()
    for k in internal_indices:
        if dist[k, k] < 0.0:
            raise ValueError(f"negative cycle detected at internal node index {k}: {dist[k, k]}")
        dist = np.minimum(dist, dist[:, k : k + 1] + dist[k : k + 1, :])
    return np.asarray(dist[np.ix_(boundary_indices, boundary_indices)], dtype=np.float64)


def post_process_row_division(reduced_matrix: FloatMatrix) -> FloatMatrix:
    """Post-processing division step normalizing non-zero boundary rows to sum to 1."""
    out = np.asarray(reduced_matrix, dtype=np.float64).copy()
    row_sums = out.sum(axis=1)
    nonzero = row_sums != 0.0
    out[nonzero] /= row_sums[nonzero, np.newaxis]
    return out

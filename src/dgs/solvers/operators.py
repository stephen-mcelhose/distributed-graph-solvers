"""Type-only stubs for algebraic state-reduction operators and post-processing division."""

from __future__ import annotations

from typing import Protocol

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


def reference_linear_schur(
    full_matrix: FloatMatrix,
    boundary_indices: tuple[int, ...],
    internal_indices: tuple[int, ...],
) -> FloatMatrix:
    """Reference A - B D^-1 C via LAPACK."""
    raise NotImplementedError


def reference_absorbing_reduction(
    transition_matrix: FloatMatrix,
    boundary_indices: tuple[int, ...],
    internal_indices: tuple[int, ...],
) -> FloatMatrix:
    """Reference A + B (I - D)^-1 C for Markov / DAG state reduction."""
    raise NotImplementedError


def post_process_row_division(reduced_matrix: FloatMatrix) -> FloatMatrix:
    """Post-processing division step normalizing reduced boundary rows."""
    raise NotImplementedError

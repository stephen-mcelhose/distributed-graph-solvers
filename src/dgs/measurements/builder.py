"""Constructors converting raw telemetry streams into well-posed measurement system matrices."""

from __future__ import annotations

from collections import defaultdict
from typing import Protocol

import numpy as np

from dgs.types import (
    EdgeEntry,
    FloatMatrix,
    MeasurementWindowSpec,
    NodeID,
    OperatorKind,
    StorageMode,
    SystemMatrixSpec,
    TelemetryEvent,
)


class MeasurementBuilder(Protocol):
    def build_matrix(
        self,
        window: MeasurementWindowSpec,
        events: list[TelemetryEvent],
    ) -> SystemMatrixSpec: ...


class RidgePrecisionBuilder:
    """Converts continuous node telemetry into an SPD Ridge precision matrix Theta.

    Given windowed node observations X (num_samples x num_nodes):
        Sigma_ridge = Cov(X) + ridge_lambda * I
        Theta       = Sigma_ridge^-1

    Why this matrix construction works for Schur state reduction:
    - Ridge shrinkage (+ lambda * I) guarantees Sigma_ridge is strictly SPD and
      invertible even when num_samples < num_nodes (Ledoit & Wolf 2004,
      https://doi.org/10.1016/S0047-259X(03)00096-4; scikit-learn Shrunk Covariance,
      https://scikit-learn.org/stable/modules/covariance.html#shrunk-covariance).
    - In a Gaussian graphical model, marginalizing internal nodes Y out of the
      precision matrix Theta via Schur complement (Theta_XX - Theta_XY Theta_YY^-1 Theta_YX)
      equals the exact marginal precision (Sigma_ridge[X, X])^-1
      (https://en.wikipedia.org/wiki/Schur_complement).
    """

    def __init__(self, ridge_lambda: float = 0.1) -> None:
        if ridge_lambda <= 0.0:
            raise ValueError(f"ridge_lambda must be > 0, got {ridge_lambda}")
        self._ridge_lambda = ridge_lambda

    def build_matrix(
        self,
        window: MeasurementWindowSpec,
        events: list[TelemetryEvent],
    ) -> SystemMatrixSpec:
        if not window.capturing_states:
            raise ValueError("window.capturing_states cannot be empty")
        if not events:
            raise ValueError("events cannot be empty")

        obs_matrix, all_nodes = _pivot_complete_samples(events)
        if obs_matrix.shape[0] < 2:
            raise ValueError(
                f"need at least 2 complete timestamp samples to estimate covariance, "
                f"got {obs_matrix.shape[0]}"
            )

        num_nodes = len(all_nodes)
        cov = np.cov(obs_matrix, rowvar=False, ddof=1)
        if cov.ndim == 0:
            cov = np.array([[float(cov)]], dtype=np.float64)
        sigma_ridge: FloatMatrix = cov + np.eye(num_nodes, dtype=np.float64) * self._ridge_lambda
        precision: FloatMatrix = np.linalg.inv(sigma_ridge)

        entries = tuple(
            EdgeEntry(all_nodes[i], all_nodes[j], float(precision[i, j]))
            for i in range(num_nodes)
            for j in range(num_nodes)
        )
        return SystemMatrixSpec(
            dataset_id=window.window_id,
            all_nodes=all_nodes,
            capturing_states=window.capturing_states,
            entries=entries,
            storage_mode=StorageMode.DENSE,
            operator_kind=OperatorKind.LINEAR_SCHUR,
        )


def _pivot_complete_samples(
    events: list[TelemetryEvent],
) -> tuple[FloatMatrix, tuple[NodeID, ...]]:
    by_ts: dict[str, dict[NodeID, float]] = defaultdict(dict)
    node_set: set[NodeID] = set()
    for ev in events:
        by_ts[ev.event_ts][ev.node_id] = ev.metric_val
        node_set.add(ev.node_id)

    all_nodes = tuple(sorted(node_set))
    complete_rows = [
        [by_ts[ts][n] for n in all_nodes]
        for ts in sorted(by_ts)
        if len(by_ts[ts]) == len(all_nodes)
    ]
    if not complete_rows:
        return np.empty((0, len(all_nodes)), dtype=np.float64), all_nodes
    return np.asarray(complete_rows, dtype=np.float64), all_nodes

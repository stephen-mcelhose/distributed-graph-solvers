"""Pre-flight diagnostics for telemetry window hygiene, Ridge shrinkage, and solver selection."""

from __future__ import annotations

from collections import defaultdict
from dataclasses import dataclass

import numpy as np

from dgs.types import NodeID, StorageMode, TelemetryEvent


@dataclass(frozen=True, slots=True)
class TelemetryHygieneReport:
    node_count: int
    raw_timestamp_count: int
    complete_sample_count: int
    completeness_ratio: float
    needs_time_bucketing: bool
    needs_ridge_shrinkage: bool
    sample_cov_condition_number: float
    recommended_ridge_lambda: float
    recommended_engine: str


def diagnose_telemetry_window(
    events: list[TelemetryEvent],
    storage_mode: StorageMode = StorageMode.DENSE,
) -> TelemetryHygieneReport:
    """Inspect raw telemetry events before constructing a measurement matrix.

    Checks three operational hygiene constraints surfaced in Layer 4/5:
    1. Timestamp alignment completeness (flags asynchronous/ragged arrivals).
    2. Sample-to-node ratio & covariance conditioning (flags need for Ridge shrinkage).
    3. Dense vs. sparse runtime envelope (recommends in-SQLite vs. hybrid local LAPACK/Go).
    """
    if not events:
        raise ValueError("events cannot be empty")

    by_ts: dict[str, dict[NodeID, float]] = defaultdict(dict)
    node_set: set[NodeID] = set()
    for ev in events:
        by_ts[ev.event_ts][ev.node_id] = ev.metric_val
        node_set.add(ev.node_id)

    all_nodes = tuple(sorted(node_set))
    node_count = len(all_nodes)
    raw_ts_count = len(by_ts)

    complete_rows = [
        [by_ts[ts][n] for n in all_nodes] for ts in sorted(by_ts) if len(by_ts[ts]) == node_count
    ]
    complete_count = len(complete_rows)
    completeness = complete_count / raw_ts_count if raw_ts_count > 0 else 0.0
    needs_bucketing = completeness < 0.8

    if complete_count < 2:
        cov_cond = float("inf")
        needs_ridge = True
        rec_lambda = 0.1
    else:
        obs = np.asarray(complete_rows, dtype=np.float64)
        cov = np.cov(obs, rowvar=False, ddof=1)
        if cov.ndim == 0:
            cov = np.array([[float(cov)]], dtype=np.float64)
        cov_cond = float(np.linalg.cond(cov))
        needs_ridge = complete_count <= node_count or cov_cond > 1e6
        mean_var = float(np.trace(cov)) / node_count
        # Simple scale-aware shrinkage heuristic proportional to mean diagonal variance
        rec_lambda = max(1e-3, 0.05 * mean_var) if needs_ridge else 0.0

    rec_engine = recommend_solver_engine(node_count=node_count, storage_mode=storage_mode)
    return TelemetryHygieneReport(
        node_count=node_count,
        raw_timestamp_count=raw_ts_count,
        complete_sample_count=complete_count,
        completeness_ratio=completeness,
        needs_time_bucketing=needs_bucketing,
        needs_ridge_shrinkage=needs_ridge,
        sample_cov_condition_number=cov_cond,
        recommended_ridge_lambda=rec_lambda,
        recommended_engine=rec_engine,
    )


def recommend_solver_engine(
    node_count: int,
    storage_mode: StorageMode,
) -> str:
    """Recommend execution engine based on Layer 4 measured SQLite vs. LAPACK envelope."""
    if storage_mode is StorageMode.SPARSE and node_count <= 60:
        return "sqlite_in_db"
    if storage_mode is StorageMode.DENSE and node_count <= 20:
        return "sqlite_in_db"
    return "hybrid_local_lapack"

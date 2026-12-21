"""TDD unit & end-to-end tests for telemetry -> Ridge precision matrix -> SQL state reduction."""

from __future__ import annotations

import sqlite3

import numpy as np
import pytest

from dgs.db.loader import SqliteMatrixRepository
from dgs.fixtures.generators import generate_telemetry_events
from dgs.measurements.builder import RidgePrecisionBuilder
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.types import MeasurementWindowSpec, OperatorKind, TelemetryEvent


def test_ridge_precision_builder_produces_spd_precision_matrix() -> None:
    events = generate_telemetry_events("stream-a", num_nodes=6, num_samples=25, seed=7)
    window = MeasurementWindowSpec(
        window_id="win-1",
        stream_id="stream-a",
        window_start=events[0].event_ts,
        window_end=events[-1].event_ts,
        constructor_kind="ridge_precision",
        capturing_states=(1, 2),
    )
    builder = RidgePrecisionBuilder(ridge_lambda=0.25)
    spec = builder.build_matrix(window, events)

    assert spec.dataset_id == "win-1"
    assert spec.all_nodes == (1, 2, 3, 4, 5, 6)
    assert spec.capturing_states == (1, 2)
    assert spec.operator_kind is OperatorKind.LINEAR_SCHUR
    assert len(spec.entries) == 36


def test_ridge_precision_builder_rejects_insufficient_samples() -> None:
    events = [
        TelemetryEvent("s1", "2026-01-01T00:00:00+00:00", 1, "latency_ms", 10.0),
        TelemetryEvent("s1", "2026-01-01T00:00:00+00:00", 2, "latency_ms", 12.0),
    ]
    window = MeasurementWindowSpec(
        window_id="win-short",
        stream_id="s1",
        window_start="2026-01-01T00:00:00+00:00",
        window_end="2026-01-01T00:00:00+00:00",
        constructor_kind="ridge_precision",
        capturing_states=(1,),
    )
    builder = RidgePrecisionBuilder(ridge_lambda=0.1)
    with pytest.raises(ValueError, match="at least 2"):
        builder.build_matrix(window, events)


def test_end_to_end_telemetry_schur_matches_exact_gaussian_marginal_precision(
    migrated_db: sqlite3.Connection,
) -> None:
    """C-11 proof: Schur complement of precision Theta onto X equals inv(Sigma_XX)."""
    # Build correlated 8-node telemetry where boundary nodes (1, 2) share latent internal factors
    rng = np.random.default_rng(101)
    num_samples = 40
    num_nodes = 8
    latent = rng.standard_normal((num_samples, 3))
    loadings = rng.standard_normal((3, num_nodes))
    obs = latent @ loadings + rng.normal(scale=0.3, size=(num_samples, num_nodes))

    events = [
        TelemetryEvent(
            stream_id="prod-mesh",
            event_ts=f"2026-01-01T00:00:{t:02d}+00:00",
            node_id=node_idx + 1,
            metric_name="latency_ms",
            metric_val=float(obs[t, node_idx]),
        )
        for t in range(num_samples)
        for node_idx in range(num_nodes)
    ]
    cap = (1, 2, 3)
    window = MeasurementWindowSpec(
        window_id="win-e2e",
        stream_id="prod-mesh",
        window_start=events[0].event_ts,
        window_end=events[-1].event_ts,
        constructor_kind="ridge_precision",
        capturing_states=cap,
    )

    ridge_lambda = 0.2
    builder = RidgePrecisionBuilder(ridge_lambda=ridge_lambda)
    spec = builder.build_matrix(window, events)

    repo = SqliteMatrixRepository(migrated_db)
    repo.save_dataset(spec)
    reducer = SqliteSchurReducer(migrated_db)
    result = reducer.reduce_to_capturing_states(spec.dataset_id, cap, OperatorKind.LINEAR_SCHUR)

    # Fundamental Gaussian marginalization identity:
    # Schur(Theta, X) == (Sigma_ridge[X, X])^-1
    sigma_ridge = np.cov(obs, rowvar=False, ddof=1) + np.eye(num_nodes) * ridge_lambda
    expected_marginal_precision = np.linalg.inv(sigma_ridge[:3, :3])

    np.testing.assert_allclose(result.reduced_matrix, expected_marginal_precision, atol=1e-10)

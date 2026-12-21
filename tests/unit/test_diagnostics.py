"""Unit tests for pre-flight telemetry hygiene diagnostics and engine recommendation."""

from __future__ import annotations

from dgs.fixtures.generators import generate_telemetry_events
from dgs.measurements.diagnostics import diagnose_telemetry_window, recommend_solver_engine
from dgs.types import StorageMode, TelemetryEvent


def test_diagnose_flags_ragged_async_timestamps_for_bucketing() -> None:
    # Each node arrives at its own distinct timestamp => 0 complete aligned rows
    events = [
        TelemetryEvent("s", "2026-01-01T00:00:00.001Z", 1, "lat", 10.0),
        TelemetryEvent("s", "2026-01-01T00:00:00.003Z", 2, "lat", 12.0),
        TelemetryEvent("s", "2026-01-01T00:00:00.007Z", 1, "lat", 11.0),
        TelemetryEvent("s", "2026-01-01T00:00:00.009Z", 2, "lat", 13.0),
    ]
    rep = diagnose_telemetry_window(events)
    assert rep.complete_sample_count == 0
    assert rep.completeness_ratio == 0.0
    assert rep.needs_time_bucketing is True
    assert rep.needs_ridge_shrinkage is True


def test_diagnose_flags_short_window_for_ridge_shrinkage() -> None:
    # 5 samples for 8 nodes (n_samples <= N => rank-deficient sample covariance)
    events = generate_telemetry_events("s", num_nodes=8, num_samples=5, seed=11)
    rep = diagnose_telemetry_window(events, storage_mode=StorageMode.DENSE)
    assert rep.completeness_ratio == 1.0
    assert rep.needs_time_bucketing is False
    assert rep.needs_ridge_shrinkage is True
    assert rep.recommended_ridge_lambda > 0.0


def test_recommend_solver_engine_matches_layer4_envelope() -> None:
    assert recommend_solver_engine(20, StorageMode.DENSE) == "sqlite_in_db"
    assert recommend_solver_engine(60, StorageMode.DENSE) == "hybrid_local_lapack"
    assert recommend_solver_engine(60, StorageMode.SPARSE) == "sqlite_in_db"
    assert recommend_solver_engine(100, StorageMode.SPARSE) == "hybrid_local_lapack"

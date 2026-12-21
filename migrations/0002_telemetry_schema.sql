-- 0002_telemetry_schema.sql
-- Telemetry stream, derived measurement edges, detectors, and calibration queue.

CREATE TABLE IF NOT EXISTS telemetry_stream (
    event_id INTEGER PRIMARY KEY AUTOINCREMENT,
    stream_id TEXT NOT NULL,
    event_ts TEXT NOT NULL DEFAULT (datetime('now')),
    node_id INTEGER NOT NULL,
    metric_name TEXT NOT NULL,
    metric_val DOUBLE PRECISION NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_telemetry_stream_window
    ON telemetry_stream (stream_id, event_ts, node_id);

CREATE TABLE IF NOT EXISTS measurement_windows (
    window_id TEXT PRIMARY KEY,
    stream_id TEXT NOT NULL,
    window_start TEXT NOT NULL,
    window_end TEXT NOT NULL,
    constructor_kind TEXT NOT NULL,
    dataset_id TEXT NOT NULL REFERENCES matrix_datasets(dataset_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS detector_decoders (
    detector_id TEXT PRIMARY KEY,
    semiring_type TEXT NOT NULL CHECK (
        semiring_type IN ('linear_schur', 'markov_absorbing', 'tropical_min_plus', 'probability', 'boolean')
    ),
    dataset_id TEXT REFERENCES matrix_datasets(dataset_id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS suggested_optimizations (
    opt_id INTEGER PRIMARY KEY AUTOINCREMENT,
    detector_id TEXT NOT NULL REFERENCES detector_decoders(detector_id) ON DELETE CASCADE,
    target_knob TEXT NOT NULL,
    suggested_delta DOUBLE PRECISION NOT NULL,
    calibration_status TEXT NOT NULL DEFAULT 'PENDING_APPROVAL' CHECK (
        calibration_status IN ('PENDING_APPROVAL', 'APPROVED', 'APPLIED', 'REJECTED')
    ),
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

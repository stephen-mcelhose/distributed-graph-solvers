# `go/detector` — Telemetry-to-Detector Calibration Loop

Wires normalized telemetry windows (`adapter.NormalizedBatch`) through `go/measurement` and `go/domain` reducers to detect boundary path-cost regressions and hidden-state regime shifts, persisting structured calibration proposals into `suggested_optimizations` (`migrations/0002_telemetry_schema.sql`).

## Domain Prose Read-Aloud

- **Path Shift Detection ([`PathShiftDetector.Evaluate`](path_shift.go#L70)):** Gates the incoming window against `measurement.DiagnoseMetricWindow` (`HygienePolicy`), builds a sparse `TropicalMinPlus` graph (optionally folding per-node `self_time_ms` via `measurement.FoldTargetDwellTime`), reduces interior nodes via `reducer.Solver[float64, semiring.TropicalMinPlus]`, establishes a baseline on the first clean window, and emits a `CalibrationProposal` for every boundary pair `(src -> dst)` whose cost regresses beyond `RegressionThreshold` or becomes unreachable (`+Inf`).
- **Regime Shift Detection ([`RegimeShiftDetector.Evaluate`](regime_shift.go#L54)):** Gates the incoming window on `HygienePolicy`, aggregates transitions into a row-stochastic Markov graph, reduces hidden interior states via `viterbi.ReduceMAPLikelihoods`, advances the boundary belief via `StepMAP`, and emits a `CalibrationProposal` whenever the dominant MAP `CapturingState` shifts.
- **Calibration Queue Persistence ([`SQLiteCalibrationStore`](sqlite_store.go#L22)):** Registers detectors in `detector_decoders` and records validated `CalibrationProposal`s into `suggested_optimizations` with initial status `PENDING_APPROVAL`.

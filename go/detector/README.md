# `go/detector` — Telemetry-to-Detector Calibration Loop *(Experimental / Prototype)*

> **Status:** Early prototype. APIs, hygiene defaults, and proposal schemas are evolving based on real-trace feedback.

Wires normalized telemetry windows (`adapter.NormalizedBatch`) through `go/measurement` and `go/domain` reducers to detect boundary latency regressions and hidden-state regime shifts, writing reviewable `CalibrationProposal`s into SQLite `suggested_optimizations` (`migrations/0002_telemetry_schema.sql`).

## End-to-End Walkthrough (OTLP JSON → `CalibrationProposal`)

Runnable source: [`example_test.go`](example_test.go) (`Example_otlpLangGraphPathShift`).

```bash
cd go && go test -v -run Example_otlpLangGraphPathShift ./detector
```

```go
// 1. Normalize OTLP JSON spans from a 4-node LangGraph agent (router -> retriever -> responder).
baseBatch, _ := otelAdapter.Normalize(baselineTrace, win1)
regBatch, _  := otelAdapter.Normalize(regressedTrace, win2) // retriever degrades +50 ms

// 2. Reduce onto CapturingStates {router, responder} and detect boundary regression > 20 ms.
det, _ := detector.NewPathShiftDetector(detector.PathShiftConfig{
    DetectorID:          "langgraph_latency_guard",
    Aggregation:         measurement.AggregateMean,
    RegressionThreshold: 20.0,
})
_, _ = det.Evaluate(ctx, baseBatch, graph.CapturingStates{routerNode, responderNode}) // baseline: 25 ms
proposals, _ := det.Evaluate(ctx, regBatch, graph.CapturingStates{routerNode, responderNode})
// Emits CalibrationProposal{TargetEntity: "route:1->4", Status: "PENDING_APPROVAL", ...} (25 ms -> 75 ms)
```

## Prototype Limits
- Proposals are written with status `PENDING_APPROVAL` — there is no automatic closed-loop actuation yet.
- Baseline is established on the first clean window (no seasonal/rolling baseline model yet).
- Persistence currently targets local SQLite (`SQLiteCalibrationStore`).

## Domain Prose Read-Aloud (Contributor Reference)

- **Path Shift Detection ([`PathShiftDetector.Evaluate`](path_shift.go#L70)):** Gates the incoming window against `measurement.DiagnoseMetricWindow` (`HygienePolicy`), builds a sparse `TropicalMinPlus` graph (optionally folding per-node `self_time_ms` via `measurement.FoldTargetDwellTime`), reduces interior nodes via `reducer.Solver[float64, semiring.TropicalMinPlus]`, establishes a baseline on the first clean window, and emits a `CalibrationProposal` for every boundary pair `(src -> dst)` whose cost regresses beyond `RegressionThreshold` or becomes unreachable (`+Inf`).
- **Regime Shift Detection ([`RegimeShiftDetector.Evaluate`](regime_shift.go#L54)):** Gates the incoming window on `HygienePolicy`, aggregates transitions into a row-stochastic Markov graph, reduces hidden interior states via `viterbi.ReduceMAPLikelihoods`, advances the boundary belief via `StepMAP`, and emits a `CalibrationProposal` whenever the dominant MAP `CapturingState` shifts.
- **Calibration Queue Persistence ([`SQLiteCalibrationStore`](sqlite_store.go#L22)):** Registers detectors in `detector_decoders` and records validated `CalibrationProposal`s into `suggested_optimizations` with initial status `PENDING_APPROVAL`.

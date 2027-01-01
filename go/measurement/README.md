# `go/measurement` — Telemetry Window Builders & Hygiene Diagnostics *(Experimental / Prototype)*

> **Status:** Early prototype. APIs, hygiene thresholds, and aggregation options are evolving based on real-trace feedback.

Translates normalized operational telemetry (`TransitionEvent`, `NodeMetricEvent`) into validated `graph.SystemGraph` and `reducer.SemiringGraph[T]` inputs, and inspects metric windows for missing samples, ragged timestamps, or rank deficiency before reduction.

## Quick Walkthrough

Runnable examples: [`example_test.go`](example_test.go) (`ExampleBuildMarkovTransitionGraph`, `ExampleDiagnoseMetricWindow`).

```bash
cd go && go test -v -run '^Example' ./measurement
```

- **Markov transition graphs ([`BuildMarkovTransitionGraph`](builder.go#L67)):** Aggregates directed [`TransitionEvent`](builder.go#L12) counts within a [`WindowSpec`](builder.go#L30) into a sparse row-stochastic `graph.SystemGraph`.
- **Window hygiene ([`DiagnoseMetricWindow`](builder.go#L92)):** Inspects [`NodeMetricEvent`](builder.go#L21) streams across `(Node, MetricName)` channels and emits a [`HygieneReport`](builder.go#L54) with a recommended [`SolverEngine`](builder.go#L39).
- **Semiring & dwell-time graphs ([`BuildSemiringTransitionGraph`](semiring_builder.go#L49), [`FoldTargetDwellTime`](semiring_builder.go#L117), [`ExpectedInteriorDwellTime`](semiring_builder.go#L163)):** Projects transition and per-node `self_time_ms` streams into `TropicalMinPlus` or `Expectation` boundary-reduction graphs.

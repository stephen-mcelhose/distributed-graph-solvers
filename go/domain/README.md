# Domain Solvers & Practitioner Guide (`go/domain/`)

Domain-native Go wrappers built on [`github.com/stephen-mcelhose/star-schur`](https://github.com/stephen-mcelhose/star-schur) (`v0.3.1`). Pick the wrapper that matches your system's vocabulary — if a solver name or metric feels unnatural for your domain, open an issue or PR to improve it.

## 1. Measure Your System

### Example: Measure an Agentic Retry Loop (Mean + Variance in One Pass)
Runnable source: [`agent/agent_test.go`](agent/agent_test.go) (`ExampleAnalyzeRetryLoop`).

```go
summary, err := agent.AnalyzeRetryLoop(ctx, agent.Workflow{
	BoundaryStates: graph.CapturingStates{1, 2}, // 1=Start, 2=VerifiedAnswer
	Steps: []agent.AgentStep{
		{From: 1, To: 3, Probability: 1.0, LatencyMS: 100}, // plan
		{From: 3, To: 3, Probability: 0.4, LatencyMS: 200}, // tool retry loop
		{From: 3, To: 2, Probability: 0.6, LatencyMS: 50},  // verified answer
	},
})
stats, _ := summary.At(1, 2)
// stats.CompletionProbability, stats.MeanLatencyMS, stats.VarianceLatencyMS, stats.StdDevLatencyMS
```
Run the full working tests: `cd go && go test -v ./domain/agent ./domain/pipeline`

### Pick a Measurement Pattern
1. **Agentic retry-loop convergence, token burn & variance:** `agent.NewRetryLoopSolver()` (mean + variance in one pass), `agent.NewExpectedTokenBurnSolver()`, `agent.NewMultiMetricSolver()` (up to 4 step metrics simultaneously), or `agent.NewMinTokenTrajectorySolver()` (exact winning trajectory).
2. **CI/CD & microservice SLA dwell, critical path & blast radius:** `pipeline.NewSLADwellSolver()`, `pipeline.NewSLAVarianceSolver()`, `pipeline.NewCriticalPathTraceSolver()`, `pipeline.BlastRadiusSolver{}` *(zero-value safe)*, `pipeline.PipelineThroughputSolver{}` *(zero-value safe)*.
3. **Shortest, widest, or cost/hop-tied routing:** `routing.NewShortestRouteTraceSolver()`, `routing.WidestPathSolver{}` *(zero-value safe)*, `routing.NewCostHopSolver()` (atomic cost-then-hops tie-breaking).
4. **Network isolation & symbolic leak diagnosis:** `netkat.ReachabilitySolver{}` *(zero-value safe)* followed by `netkat.PathRegexSolver{}` on any failing port pair.
5. **Hidden-state (HMM) decoding & factor-graph marginals:** `viterbi.NewLogMAPTrellisSolver()`, `viterbi.NewLogForwardMarginalSolver()`, `factor.NewMarginalizeSolver()`.
6. **Electrical / Laplacian boundary admittance & line sensitivity:** `kron.ReduceGrid` / `kron.ReduceGridWithSensitivity`.

## 2. Evolve Your System *(Experimental / Prototype)*

To close the loop on live traces, chain ingestion → window measurement → shift detection:
1. **Detect boundary latency regressions on live traces:** [`OTelSpanAdapter`](../adapter/README.md) → [`BuildSemiringTransitionGraph`](../measurement/semiring_builder.go) + [`FoldTargetDwellTime`](../measurement/semiring_builder.go) → [`PathShiftDetector`](../detector/README.md) → [`SQLiteCalibrationStore`](../detector/sqlite_store.go).
2. **Detect verification-loop churn & hidden-regime shifts:** [`OTelSpanAdapter`](../adapter/README.md) → [`BuildMarkovTransitionGraph`](../measurement/builder.go) + [`ExpectedInteriorDwellTime`](../measurement/semiring_builder.go) → [`RegimeShiftDetector`](../detector/README.md).
3. **Run the complete OTLP → proposal walkthrough:** `cd go && go test -v -run Example_otlpLangGraphPathShift ./detector` (see [`go/detector/README.md`](../detector/README.md)).

---

## 3. Reference: All 7 Domain Packages & Underlying `star-schur` RFD Cards

Verified automatically against `go/domain/*/*.go` by [`scripts/check_domain_solvers.py`](../../scripts/check_domain_solvers.py) (`make domain-check`).

| Domain Package | Exported Solvers | Underlying `star-schur` RFD Cards |
| :--- | :--- | :--- |
| [`agent`](agent/README.md) | `agent.RetryLoopSolver`, `agent.MultiMetricSolver`, `agent.GoalFitnessSolver`, `agent.ExpectedTokenBurnSolver`, `agent.ExpectedToolCallsSolver`, `agent.MostLikelyTrajectorySolver`, `agent.ResolutionProbabilitySolver`, `agent.MinTokenPathSolver`, `agent.MinTokenTrajectorySolver` | [`second_order_expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/second_order_expectation.md), [`dual`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/dual.md), [`lexicographic`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/lexicographic.md), [`expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/expectation.md), [`maxproduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/maxproduct.md), [`sumproduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/sumproduct.md), [`tropical`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/tropical.md), [`shortlex`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/shortlex.md) |
| [`pipeline`](pipeline/README.md) | `pipeline.SLADwellSolver`, `pipeline.PipelineCostSolver`, `pipeline.RetryAmplificationSolver`, `pipeline.SLAVarianceSolver`, `pipeline.MultiMetricPipelineSolver`, `pipeline.LineageSolver` *(zero-value safe)*, `pipeline.PipelineThroughputSolver` *(zero-value safe)*, `pipeline.BlastRadiusSolver` *(zero-value safe)*, `pipeline.BestCaseLatencySolver`, `pipeline.BestCaseTraceSolver`, `pipeline.CriticalPathSolver`, `pipeline.CriticalPathTraceSolver`, `pipeline.CompletionProbabilitySolver` | [`expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/expectation.md), [`second_order_expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/second_order_expectation.md), [`dual`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/dual.md), [`provenance`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/provenance.md), [`bottleneck`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/bottleneck.md), [`boolean`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/boolean.md), [`tropical`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/tropical.md), [`sumproduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/sumproduct.md) |
| [`routing`](routing/README.md) | `routing.ShortestPathSolver`, `routing.ShortestRouteTraceSolver`, `routing.LowestCostSolver`, `routing.MinHopSolver`, `routing.WorstCaseDelaySolver`, `routing.WidestPathSolver` *(zero-value safe)*, `routing.MaxLinkSLASolver` *(zero-value safe)*, `routing.CostHopSolver`, `routing.LatencyCostSolver`, `routing.RouteReachabilitySolver` *(zero-value safe)*, `routing.MostReliableRouteSolver`, `routing.ExpectedRouteLatencySolver` | [`tropical`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/tropical.md), [`bottleneck`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/bottleneck.md), [`lexicographic`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/lexicographic.md), [`shortlex`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/shortlex.md), [`boolean`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/boolean.md), [`maxproduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/maxproduct.md), [`expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/expectation.md) |
| [`netkat`](netkat/README.md) | `netkat.ReachabilitySolver` *(zero-value safe)*, `netkat.PathRegexSolver` *(zero-value safe)*, `netkat.ACLRuleLineageSolver` *(zero-value safe)*, `netkat.PolicyBandwidthSolver` *(zero-value safe)*, `netkat.MinHopPolicySolver` | [`boolean`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/boolean.md), [`regexp`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/regexp.md), [`provenance`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/provenance.md), [`bottleneck`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/bottleneck.md), [`shortlex`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/shortlex.md) |
| [`viterbi`](viterbi/README.md) | `viterbi.MAPTrellisSolver`, `viterbi.LogMAPTrellisSolver`, `viterbi.NegLogMAPTrellisSolver`, `viterbi.NegLogMAPPathSolver`, `viterbi.LogForwardMarginalSolver`, `viterbi.ExpectedStateDwellTrellisSolver` | [`maxproduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/maxproduct.md), [`tropical`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/tropical.md), [`log`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/log.md), [`expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/expectation.md), [`shortlex`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/shortlex.md) |
| [`factor`](factor/README.md) | `factor.MarginalizeSolver`, `factor.LogPartitionSolver`, `factor.MaxMarginalsSolver`, `factor.FactorEntropySolver`, `factor.MomentMatchingSolver` | [`sumproduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/sumproduct.md), [`log`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/log.md), [`maxproduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/maxproduct.md), [`expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/expectation.md), [`second_order_expectation`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/second_order_expectation.md) |
| [`kron`](kron/README.md) | `kron.KronCircuitSolver`, `kron.SpringStiffnessSolver`, `kron.DiffusionConductanceSolver`, `kron.LineSensitivitySolver`, `kron.MultiLineSensitivitySolver` *(expect Fundamental Form $M = I - Y$)* | [`field`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/field.md), [`dual`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/docs/semiring-catalog/dual.md) |

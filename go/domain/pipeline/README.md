# `go/domain/pipeline` — Microservice SLA Dwell Time & Dependency Lineage

Fold internal request-pipeline stages (Auth, Cache, Queues, Databases, Retry Loops) onto your API boundary states (`API -> Response`) to answer two operational questions on the **same subsystem box**:

1. **Performance (`AnalyzeSLADwellTime`):** What is the exact expected SLA dwell time across cache hits, cache misses, and database lock retries? (Backed by `semiring.Expectation` + `reducer.ExpectationGuard()`.)
2. **Audit (`TraceDependencyLineage`):** Which combinations of upstream services and retry loops can touch a response? (Backed by `semiring.Provenance`.)

## Quick Start

```go
pipe := pipeline.Pipeline{
	BoundaryStates: graph.CapturingStates{1, 2}, // 1=API, 2=Response
	Steps: []pipeline.ServiceStep{
		{From: 1, To: 3, Probability: 1.0, LatencyMS: 15, LineageTag: "auth"},
		{From: 3, To: 4, Probability: 1.0, LatencyMS: 5, LineageTag: "cache"},
		{From: 4, To: 2, Probability: 0.7, LatencyMS: 2, LineageTag: "hit"},
		{From: 4, To: 5, Probability: 0.3, LatencyMS: 10, LineageTag: "miss"},
		{From: 5, To: 5, Probability: 0.2, LatencyMS: 40, LineageTag: "db_retry"},
		{From: 5, To: 2, Probability: 0.8, LatencyMS: 30, LineageTag: "db"},
	},
}

dwell, _ := pipeline.AnalyzeSLADwellTime(ctx, pipe)
lineage, _ := pipeline.TraceDependencyLineage(ctx, pipe)
```

## Domain Prose Read-Aloud (Contributor Reference)

- **SLA Dwell Time ([`AnalyzeSLADwellTime`](pipeline.go#L72)):** Validates [`Pipeline`](pipeline.go#L28) [`ServiceStep`](pipeline.go#L17) probabilities and latencies, wraps edges into `semiring.ExpectationValue` via [`SLADwellGraph`](solvers.go#L25) and [`NewSLADwellSolver`](solvers.go#L37), folds interior stages onto `BoundaryStates`, and returns [`SLADwellSummary`](pipeline.go#L43) ([`SLADwellSummary.At`](pipeline.go#L50) → [`SLADwellStats`](pipeline.go#L36)).
- **Dependency Lineage ([`TraceDependencyLineage`](pipeline.go#L126)):** Validates step lineage tags, builds a [`LineageGraph`](solvers.go#L73) over [`LineageSolver`](solvers.go#L76), collapses interior fan-out and retry loops into exact symbolic provenance expressions, and returns [`LineageSummary`](pipeline.go#L56) ([`LineageSummary.Lineage`](pipeline.go#L64)).
- **Additional Domain Solvers ([`solvers.go`](solvers.go#L25)):** Exposes typed solvers for variance ([`NewSLAVarianceSolver`](solvers.go#L54)), 4-metric simultaneous burn ([`NewMultiMetricPipelineSolver`](solvers.go#L65)), throughput ([`PipelineThroughputSolver`](solvers.go#L79)), blast radius ([`BlastRadiusSolver`](solvers.go#L82)), critical/best-case paths ([`NewCriticalPathTraceSolver`](solvers.go#L115), [`NewBestCaseTraceSolver`](solvers.go#L123)), and completion probability ([`NewCompletionProbabilitySolver`](solvers.go#L104)).

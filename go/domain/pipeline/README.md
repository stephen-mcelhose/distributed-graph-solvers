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

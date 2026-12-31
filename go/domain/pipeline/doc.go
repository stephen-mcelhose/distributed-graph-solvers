// Package pipeline provides microservice and data-pipeline domain wrappers over
// [github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer] and
// [github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring].
//
// It folds internal service stages (auth, caches, queues, databases, retry loops)
// onto declared API boundary states to compute:
//   - [AnalyzeSLADwellTime]: exact end-to-end expected SLA dwell time across cache
//     hits, cache misses, and internal retries via [semiring.Expectation].
//   - [TraceDependencyLineage]: exact symbolic dependency lineage showing every
//     combination of upstream services that can affect a boundary response via
//     [semiring.Provenance].
package pipeline

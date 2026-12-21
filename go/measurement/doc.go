// Package measurement translates raw operational telemetry streams into
// well-posed [graph.SystemGraph] values and provides pre-flight window hygiene
// diagnostics.
//
// # Telemetry Pipelines
//
//   - [BuildMarkovTransitionGraph] aggregates directed [TransitionEvent]
//     observations (RPC spans, agent handoffs, state transitions) into a sparse
//     row-stochastic [graph.SystemGraph] ready for reducer.StateReducer.
//   - [DiagnoseMetricWindow] inspects continuous [NodeMetricEvent] windows keyed
//     by distinct (Node, MetricName) channels, flagging ragged asynchronous
//     timestamps, rank-deficient windows needing Ridge shrinkage, mixed streams,
//     duplicate instants, and the recommended [SolverEngine].
package measurement

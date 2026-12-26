// Package detector wires normalized telemetry windows ([adapter.NormalizedBatch])
// through [go/measurement] and [go/domain] solvers to detect boundary path-cost
// regressions and hidden-state regime shifts, emitting structured
// [CalibrationProposal] records into the SQLite suggested_optimizations queue.
package detector

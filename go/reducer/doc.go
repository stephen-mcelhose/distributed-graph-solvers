// Package reducer implements algebraic Schur-complement state reduction over
// operational [graph.SystemGraph] values, both sequentially and via parallel
// subdomain scatter-gather.
//
// # Quickstart
//
// Construct a [StateReducer] with [DefaultConditioningPolicy], then call:
//
//   - [StateReducer.ReduceToCapturingStates] for single-domain reduction onto
//     [graph.CapturingStates].
//   - [StateReducer.ReduceAcrossSubdomains] for concurrent scatter-gather over
//     disjoint internal subdomains separated by [graph.CapturingStates].
//   - [AuditSubdomainBoundaries] as a pre-flight check for leaking
//     [graph.BackdoorEdge] couplings before parallel reduction.
//   - [ConditionOnBoundarySurvival] to normalize rows of a substochastic Markov
//     [graph.BoundaryOperator] onto conditional first-return probabilities.
//
// # Preconditions
//
//   - [graph.SystemGraph.OperatorFamily] must be declared and valid, and all
//     edge weights must be finite (no NaN or Inf).
//   - Equilibrium graphs must be nonsingular along unpivoted 2x2 / 1x1
//     elimination (guaranteed for SPD and strictly diagonally dominant systems).
//   - Markov graphs must have no closed trapping loop wholly inside internal
//     nodes (spectral radius rho(D) < 1).
//   - Parallel scatter-gather requires Capturing States to form a true vertex
//     separator; any cross-subdomain edge causes [StateReducer.ReduceAcrossSubdomains]
//     to fail fast with [*BackdoorEdgesError].
package reducer

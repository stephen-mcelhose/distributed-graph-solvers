// Package graph defines the domain vocabulary for operational system graphs,
// observable Capturing States, and declared algebraic operator families.
//
// # Core Concepts
//
// A [SystemGraph] represents an operational system (service mesh, agentic
// workflow, electrical microgrid, or sensor network) as weighted directed
// couplings ([Edge]) between domain-identified nodes ([NodeID]).
//
// Callers designate an ordered subset of observable boundary nodes
// ([CapturingStates]). Eliminating all remaining internal nodes produces an
// M x M [BoundaryOperator] aligned strictly to [CapturingStates] order, with
// safe node-ID lookup via [BoundaryOperator.At].
//
// # Declaring the Operator Family
//
// Every [SystemGraph] must explicitly declare its [OperatorFamily] at ingestion
// based on what edge weights physically mean—never infer it from raw matrix
// values:
//
//   - [OperatorFamilyEquilibrium]: symmetric positive definite precision
//     matrices, covariance inverses, and graph Laplacians (S = A - B D^-1 C).
//   - [OperatorFamilyMarkovTransition]: directed row-stochastic transition
//     matrices reduced via the (I - M) shift (P_X = A + B (I - D)^-1 C).
//   - [OperatorFamilyAcyclicPath]: directed acyclic graph path weights reduced
//     via the (I - M) shift.
//   - [OperatorFamilyTropicalMinPlus]: shortest-path / minimum-cost graphs
//     reduced via (min, +) Kleene-star closure.
package graph

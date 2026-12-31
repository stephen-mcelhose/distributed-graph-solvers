package factor

import (
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Domain metric aliases for probabilistic graphical models.
type (
	// PotentialValue is a non-negative pairwise factor potential φ(u, v) >= 0.
	PotentialValue = float64
	// LogPotential is a non-positive log-potential log(φ) <= 0.
	LogPotential = float64
)

// PotentialGraph is the pairwise graphical-model graph weighted by PotentialValue.
type PotentialGraph = reducer.Graph[PotentialValue]

// MarginalizeSolver is the sum-product solver eliminating interior variables to compute unnormalized marginals.
type MarginalizeSolver = reducer.Solver[PotentialValue, semiring.SumProduct]

// LogPartitionSolver is the log-semiring solver for numerically stable LogPotential variable elimination.
type LogPartitionSolver = reducer.Solver[LogPotential, semiring.Log]

// MaxMarginalsSolver is the max-product solver for most probable explanation (MPE) factor elimination.
type MaxMarginalsSolver = reducer.Solver[PotentialValue, semiring.MaxProduct]

// NewMarginalizeSolver constructs a guarded SumProduct solver for factor marginalization.
func NewMarginalizeSolver() MarginalizeSolver {
	return MarginalizeSolver{Rig: semiring.SumProduct{}, Guard: reducer.SumProductGuard()}
}

// NewLogPartitionSolver constructs a guarded Log-semiring solver for log-partition elimination.
func NewLogPartitionSolver() LogPartitionSolver {
	return LogPartitionSolver{Rig: semiring.Log{}, Guard: reducer.LogGuard()}
}

// NewMaxMarginalsSolver constructs a guarded MaxProduct solver for max-marginal MPE elimination.
func NewMaxMarginalsSolver() MaxMarginalsSolver {
	return MaxMarginalsSolver{Rig: semiring.MaxProduct{}, Guard: reducer.MaxProductGuard()}
}

// FactorEntropyGraph is the graphical model graph carrying factor weights and log-potentials for entropy estimation.
type FactorEntropyGraph = reducer.Graph[semiring.ExpectationValue]

// FactorEntropySolver is the expectation solver for Entropy Message Passing over factor graphs.
type FactorEntropySolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// MomentMatchingGraph is the graphical model graph carrying first- and second-order factor moments.
type MomentMatchingGraph = reducer.Graph[semiring.SecondOrderExpectationValue]

// MomentMatchingSolver is the second-order expectation solver for variance and Fisher-information updates.
type MomentMatchingSolver = reducer.Solver[semiring.SecondOrderExpectationValue, semiring.SecondOrderExpectation]

// NewFactorEntropySolver constructs a guarded Expectation solver for factor entropy message passing.
func NewFactorEntropySolver() FactorEntropySolver {
	return FactorEntropySolver{Rig: semiring.Expectation{}, Guard: reducer.ExpectationGuard()}
}

// NewMomentMatchingSolver constructs a guarded SecondOrderExpectation solver for moment matching.
func NewMomentMatchingSolver() MomentMatchingSolver {
	return MomentMatchingSolver{Rig: semiring.SecondOrderExpectation{}, Guard: reducer.SecondOrderExpectationGuard()}
}

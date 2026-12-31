package viterbi

import (
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Domain metric aliases for discrete HMM trellises.
type (
	// Probability is a transition likelihood in [0, 1].
	Probability = float64
	// LogProbability is a non-positive log-likelihood log(p) <= 0.
	LogProbability = float64
	// Surprisal is a non-negative negative-log-likelihood -log(p) >= 0.
	Surprisal = float64
	// StateSequence is the encoded hidden-state sequence along a decoded trellis path (ShortLex token stream).
	StateSequence = string
)

// MAPTrellisGraph is the discrete HMM trellis weighted by transition Probability.
type MAPTrellisGraph = reducer.Graph[Probability]

// MAPTrellisSolver is the max-product solver for Maximum A Posteriori (MAP) path likelihoods.
type MAPTrellisSolver = reducer.Solver[Probability, semiring.MaxProduct]

// LogMAPTrellisSolver is the max-plus solver for underflow-safe MAP decoding using LogProbability weights.
type LogMAPTrellisSolver = reducer.Solver[LogProbability, semiring.TropicalMaxPlus]

// NegLogMAPTrellisSolver is the min-plus solver for MAP decoding using Surprisal (-log(p)) weights.
type NegLogMAPTrellisSolver = reducer.Solver[Surprisal, semiring.TropicalMinPlus]

// NewMAPTrellisSolver constructs a guarded MaxProduct solver for MAP path likelihoods.
func NewMAPTrellisSolver() MAPTrellisSolver {
	return MAPTrellisSolver{Rig: semiring.MaxProduct{}, Guard: reducer.MaxProductGuard()}
}

// NewLogMAPTrellisSolver constructs a guarded TropicalMaxPlus solver for log-space MAP decoding.
func NewLogMAPTrellisSolver() LogMAPTrellisSolver {
	return LogMAPTrellisSolver{Rig: semiring.TropicalMaxPlus{}, Guard: reducer.TropicalMaxPlusGuard()}
}

// NewNegLogMAPTrellisSolver constructs a guarded TropicalMinPlus solver for negative-log MAP decoding.
func NewNegLogMAPTrellisSolver() NegLogMAPTrellisSolver {
	return NegLogMAPTrellisSolver{Rig: semiring.TropicalMinPlus{}, Guard: reducer.TropicalMinPlusGuard()}
}

// LogForwardMarginalGraph is the discrete HMM trellis weighted by LogProbability.
type LogForwardMarginalGraph = reducer.Graph[LogProbability]

// LogForwardMarginalSolver is the log-semiring solver summing total forward likelihood across all hidden paths.
type LogForwardMarginalSolver = reducer.Solver[LogProbability, semiring.Log]

// NewLogForwardMarginalSolver constructs a guarded Log-semiring solver for forward marginalization.
func NewLogForwardMarginalSolver() LogForwardMarginalSolver {
	return LogForwardMarginalSolver{Rig: semiring.Log{}, Guard: reducer.LogGuard()}
}

// ExpectedStateDwellTrellisGraph is the semi-Markov trellis carrying transition probability and state dwell time.
type ExpectedStateDwellTrellisGraph = reducer.Graph[semiring.ExpectationValue]

// ExpectedStateDwellTrellisSolver is the expectation solver for expected dwell time across hidden trellis states.
type ExpectedStateDwellTrellisSolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// NewExpectedStateDwellTrellisSolver constructs a guarded Expectation solver for expected trellis dwell time.
func NewExpectedStateDwellTrellisSolver() ExpectedStateDwellTrellisSolver {
	return ExpectedStateDwellTrellisSolver{Rig: semiring.Expectation{}, Guard: reducer.ExpectationGuard()}
}

// NegLogMAPPathSolver is the lexicographic solver returning minimum Surprisal (-log p) and the exact MAP StateSequence.
type NegLogMAPPathSolver = reducer.Solver[semiring.Tuple[Surprisal, StateSequence], semiring.Lexicographic[Surprisal, StateSequence]]

// NewNegLogMAPPathSolver constructs a guarded (TropicalMinPlus, ShortLex) solver for exact Viterbi MAP path decoding.
func NewNegLogMAPPathSolver() NegLogMAPPathSolver {
	return NegLogMAPPathSolver{
		Rig: semiring.Lexicographic[Surprisal, StateSequence]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.ShortLex{},
		},
		Guard: reducer.LexicographicGuard[Surprisal, StateSequence](reducer.TropicalMinPlusGuard(), nil),
	}
}

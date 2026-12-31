package agent

import (
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Domain metric aliases for cyclic agent workflows.
type (
	// GoalGain is the net progress earned by a plan step (may be negative for penalties).
	GoalGain = float64
	// Latency is the per-step wall-clock execution latency in milliseconds.
	Latency = float64
	// Probability is the step transition probability in [0, 1].
	Probability = float64
	// TokenCost is the token consumption of a workflow step.
	TokenCost = float64
	// TrajectoryTrace is the encoded step sequence along an agent trajectory (ShortLex token stream).
	TrajectoryTrace = string
)

// RetryLoopGraph is the cyclic agent workflow graph carrying latency moments across retry loops.
type RetryLoopGraph = reducer.Graph[semiring.SecondOrderExpectationValue]

// RetryLoopSolver is the second-order expectation solver for resolution probability, mean latency, and variance.
type RetryLoopSolver = reducer.Solver[semiring.SecondOrderExpectationValue, semiring.SecondOrderExpectation]

// NewRetryLoopSolver constructs a guarded SecondOrderExpectation solver for agent retry loops.
func NewRetryLoopSolver() RetryLoopSolver {
	return RetryLoopSolver{Rig: semiring.SecondOrderExpectation{}, Guard: reducer.SecondOrderExpectationGuard()}
}

// MultiMetricGraph is the cyclic agent workflow graph tracking probability plus 4 simultaneous metrics.
type MultiMetricGraph = reducer.Graph[semiring.VectorDual4Value[float64]]

// MultiMetricSolver is the 4-channel dual solver for agent latency, hops, token cost, and surprisal.
type MultiMetricSolver = reducer.Solver[semiring.VectorDual4Value[float64], semiring.VectorDual4[float64]]

// NewMultiMetricSolver constructs a guarded VectorDual4[SumProduct] solver for 4-channel agent metrics.
func NewMultiMetricSolver() MultiMetricSolver {
	return MultiMetricSolver{
		Rig:   semiring.VectorDual4[float64]{Base: semiring.SumProduct{}},
		Guard: reducer.VectorDual4SumProductGuard(),
	}
}

// GoalFitnessGraph is the agent plan graph carrying (GoalGain, Latency) tuples.
type GoalFitnessGraph = reducer.Graph[semiring.Tuple[GoalGain, Latency]]

// GoalFitnessSolver is the lexicographic solver maximizing net GoalGain and breaking ties by lowest Latency.
type GoalFitnessSolver = reducer.Solver[semiring.Tuple[GoalGain, Latency], semiring.Lexicographic[GoalGain, Latency]]

// NewGoalFitnessSolver constructs a guarded lexicographic (TropicalMaxPlus, TropicalMinPlus) solver
// that rejects reward-hacking (positive-gain) cycles.
func NewGoalFitnessSolver() GoalFitnessSolver {
	return GoalFitnessSolver{
		Rig: semiring.Lexicographic[GoalGain, Latency]{
			SemiringA: semiring.TropicalMaxPlus{},
			SemiringB: semiring.TropicalMinPlus{},
		},
		Guard: reducer.LexicographicGuard(reducer.TropicalMaxPlusGuard(), func(src, dst graph.NodeID, latency Latency) error {
			if !(latency >= 0.0 && latency < math.Inf(1)) {
				return fmt.Errorf("step (%d -> %d) has invalid latency %v", src, dst, latency)
			}
			return nil
		}),
	}
}

// ExpectedTokenBurnSolver is the expectation solver for mean token consumption to workflow completion.
type ExpectedTokenBurnSolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// ExpectedToolCallsSolver is the expectation solver for mean tool invocations to workflow completion.
type ExpectedToolCallsSolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// MostLikelyTrajectorySolver is the max-product solver for the single highest-Probability tool trajectory.
type MostLikelyTrajectorySolver = reducer.Solver[Probability, semiring.MaxProduct]

// ResolutionProbabilitySolver is the sum-product solver for total Probability of reaching Resolved vs. EscalatedToHuman.
type ResolutionProbabilitySolver = reducer.Solver[Probability, semiring.SumProduct]

// MinTokenPathSolver is the min-plus solver for the lowest-TokenCost successful trajectory.
type MinTokenPathSolver = reducer.Solver[TokenCost, semiring.TropicalMinPlus]

// NewExpectedTokenBurnSolver constructs a guarded Expectation solver for expected token burn.
func NewExpectedTokenBurnSolver() ExpectedTokenBurnSolver {
	return ExpectedTokenBurnSolver{Rig: semiring.Expectation{}, Guard: reducer.ExpectationGuard()}
}

// NewExpectedToolCallsSolver constructs a guarded Expectation solver for expected tool calls.
func NewExpectedToolCallsSolver() ExpectedToolCallsSolver { return NewExpectedTokenBurnSolver() }

// NewMostLikelyTrajectorySolver constructs a guarded MaxProduct solver for the most-likely trajectory.
func NewMostLikelyTrajectorySolver() MostLikelyTrajectorySolver {
	return MostLikelyTrajectorySolver{Rig: semiring.MaxProduct{}, Guard: reducer.MaxProductGuard()}
}

// NewResolutionProbabilitySolver constructs a guarded SumProduct solver for resolution probability.
func NewResolutionProbabilitySolver() ResolutionProbabilitySolver {
	return ResolutionProbabilitySolver{Rig: semiring.SumProduct{}, Guard: reducer.SumProductGuard()}
}

// NewMinTokenPathSolver constructs a guarded TropicalMinPlus solver for minimum-token paths.
func NewMinTokenPathSolver() MinTokenPathSolver {
	return MinTokenPathSolver{Rig: semiring.TropicalMinPlus{}, Guard: reducer.TropicalMinPlusGuard()}
}

// MinTokenTrajectorySolver is the lexicographic solver returning lowest TokenCost and the exact winning TrajectoryTrace.
type MinTokenTrajectorySolver = reducer.Solver[semiring.Tuple[TokenCost, TrajectoryTrace], semiring.Lexicographic[TokenCost, TrajectoryTrace]]

// NewMinTokenTrajectorySolver constructs a guarded (TropicalMinPlus, ShortLex) solver for minimum-token trajectory traces.
func NewMinTokenTrajectorySolver() MinTokenTrajectorySolver {
	return MinTokenTrajectorySolver{
		Rig: semiring.Lexicographic[TokenCost, TrajectoryTrace]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.ShortLex{},
		},
		Guard: reducer.LexicographicGuard[TokenCost, TrajectoryTrace](reducer.TropicalMinPlusGuard(), nil),
	}
}

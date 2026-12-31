package agent

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// PlanStep models one directed step inside an agent plan (for example
// Search -> DraftAnswer or Verify -> Submit) with the goal progress it earns and the
// time it takes.
//
// GoalGain is NET progress toward the goal: price in anything you want the agent to
// economize (for example reward minus token cost) before building the step. This is
// the composition knob: a richer objective is a transform of the edge weights, not a
// new solver. GoalGain MAY be negative (a penalty) and MUST be finite.
// LatencyMS MUST be finite and non-negative.
type PlanStep struct {
	From      graph.NodeID
	To        graph.NodeID
	GoalGain  float64
	LatencyMS float64
}

// Plan defines an agent plan graph with retained BoundaryStates (for example
// TaskReceived and GoalMet) and optional Subdomains for parallel scatter-gather.
type Plan struct {
	BoundaryStates graph.CapturingStates
	Steps          []PlanStep
	Subdomains     map[graph.NodeID]graph.SubdomainID
}

// GoalFitness is the reduced answer between two boundary states: the highest total
// goal gain any route earns, and the lowest latency among the routes that earn it.
type GoalFitness struct {
	// Reachable is false when no route connects the two boundary states.
	Reachable bool
	// BestGoalGain is the maximum total GoalGain over all routes (0 when !Reachable).
	BestGoalGain float64
	// LatencyMS is the minimum total latency among routes achieving BestGoalGain
	// (0 when !Reachable).
	LatencyMS float64
}

// GoalFitnessSummary holds the reduced M×M goal-fitness matrix aligned strictly to
// Plan.BoundaryStates.
type GoalFitnessSummary struct {
	BoundaryStates    graph.CapturingStates
	Fitness           [][]GoalFitness
	EliminationPasses int
}

// At looks up the reduced GoalFitness from source boundary state to target boundary state.
func (s GoalFitnessSummary) At(from, to graph.NodeID) (GoalFitness, bool) {
	r, c := findBoundaryPair(s.BoundaryStates, from, to)
	if r < 0 || c < 0 || r >= len(s.Fitness) || c >= len(s.Fitness[r]) {
		return GoalFitness{}, false
	}
	return s.Fitness[r][c], true
}

// AnalyzeGoalFitness folds every internal plan step onto plan.BoundaryStates and
// returns, for each boundary pair, the best goal gain and the fastest route that
// achieves it.
//
// It composes two rigs with [semiring.Lexicographic]: [semiring.TropicalMaxPlus]
// (maximize total goal gain) as the primary objective and [semiring.TropicalMinPlus]
// (minimize latency) as the tie-breaker, so latency is only compared between routes
// that earn exactly the same goal gain.
//
// A reward-hacking loop (a cycle whose total GoalGain is positive, such as an agent
// grading its own answer for a bonus every pass) has no maximum, so it is rejected
// with a [*reducer.CycleHazardError] instead of returning an unbounded score. Loops
// with zero or negative total gain are accepted and never improve the result.
func AnalyzeGoalFitness(ctx context.Context, plan Plan) (GoalFitnessSummary, error) {
	if ctx == nil {
		return GoalFitnessSummary{}, errors.New("context must not be nil")
	}
	edges := make([]reducer.SemiringEdge[semiring.Tuple[float64, float64]], len(plan.Steps))
	for i, step := range plan.Steps {
		if !(math.Abs(step.GoalGain) < math.Inf(1)) {
			return GoalFitnessSummary{}, fmt.Errorf("step (%d -> %d) has non-finite goal gain %v", step.From, step.To, step.GoalGain)
		}
		if !(step.LatencyMS >= 0.0 && step.LatencyMS < math.Inf(1)) {
			return GoalFitnessSummary{}, fmt.Errorf("step (%d -> %d) has invalid latency %v", step.From, step.To, step.LatencyMS)
		}
		edges[i] = reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
			SourceNode: step.From,
			TargetNode: step.To,
			Weight:     semiring.Tuple[float64, float64]{First: step.GoalGain, Second: step.LatencyMS},
		}
	}
	sg := reducer.SemiringGraph[semiring.Tuple[float64, float64]]{
		CapturingStates: plan.BoundaryStates,
		Edges:           edges,
		Subdomains:      plan.Subdomains,
	}
	bestGoalThenFastest := semiring.Lexicographic[float64, float64]{
		SemiringA: semiring.TropicalMaxPlus{},
		SemiringB: semiring.TropicalMinPlus{},
	}
	guard := rewardHackingGuard()

	var (
		res reducer.SemiringReductionResult[semiring.Tuple[float64, float64]]
		err error
	)
	if len(plan.Subdomains) > 0 {
		res, err = reducer.ReduceSemiringAcrossSubdomains(ctx, bestGoalThenFastest, sg, guard)
	} else {
		res, err = reducer.ReduceSemiringToCapturingStates(ctx, bestGoalThenFastest, sg, guard)
	}
	if err != nil {
		return GoalFitnessSummary{}, err
	}

	m := len(res.CapturingStates)
	fitness := make([][]GoalFitness, m)
	for i := range m {
		fitness[i] = make([]GoalFitness, m)
		for j := range m {
			v := res.Values[i][j]
			if v.First > math.Inf(-1) {
				fitness[i][j] = GoalFitness{Reachable: true, BestGoalGain: v.First, LatencyMS: v.Second}
			}
		}
	}
	return GoalFitnessSummary{
		BoundaryStates:    res.CapturingStates,
		Fitness:           fitness,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

// rewardHackingGuard lifts [reducer.TropicalMaxPlusGuard] (which rejects positive
// self-loops and positive 2-cycles) onto the (GoalGain, LatencyMS) tuple by checking
// only the goal-gain channel: latency is never negative, so it cannot create a cycle hazard.
func rewardHackingGuard() reducer.SemiringGuard[semiring.Tuple[float64, float64]] {
	gain := reducer.TropicalMaxPlusGuard()
	return reducer.SemiringGuard[semiring.Tuple[float64, float64]]{
		CheckPair: func(p0, p1 graph.NodeID, d00, d01, d10, d11 semiring.Tuple[float64, float64]) error {
			return gain.CheckPair(p0, p1, d00.First, d01.First, d10.First, d11.First)
		},
		CheckScalar: func(p0 graph.NodeID, d00 semiring.Tuple[float64, float64]) error {
			return gain.CheckScalar(p0, d00.First)
		},
	}
}

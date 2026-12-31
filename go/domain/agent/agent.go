package agent

import (
	"context"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Transition models one directed step inside an agent workflow (e.g., Planner -> ToolCall
// or Verifier -> Planner retry) with transition probability and per-step operational costs.
type Transition struct {
	From        graph.NodeID
	To          graph.NodeID
	Probability float64
	LatencyMS   float64
	Hops        float64
	TokenCost   float64
	Surprisal   float64
}

// Workflow defines an agent graph with retained BoundaryStates (e.g., PromptIngress,
// Resolved, EscalatedToHuman) and optional Subdomains for parallel scatter-gather.
type Workflow struct {
	BoundaryStates graph.CapturingStates
	Transitions    []Transition
	Subdomains     map[graph.NodeID]graph.SubdomainID
}

// OutcomeStats summarizes absorbing completion probability, conditional mean latency,
// and latency spread (variance & standard deviation) between two boundary states.
type OutcomeStats struct {
	Probability        float64
	MeanLatencyMS      float64
	VarianceLatencyMS2 float64
	StdDevLatencyMS    float64
}

// RetryLoopSummary holds the reduced second-order latency distribution aligned
// to Workflow.BoundaryStates.
type RetryLoopSummary struct {
	BoundaryStates    graph.CapturingStates
	Stats             [][]OutcomeStats
	EliminationPasses int
}

// At looks up the reduced OutcomeStats from source boundary state to target boundary state.
func (s RetryLoopSummary) At(from, to graph.NodeID) (OutcomeStats, bool) {
	r, c := findBoundaryPair(s.BoundaryStates, from, to)
	if r < 0 || c < 0 || r >= len(s.Stats) || c >= len(s.Stats[r]) {
		return OutcomeStats{}, false
	}
	return s.Stats[r][c], true
}

// MultiMetricStats holds absorbing probability plus four simultaneous conditional
// expected metrics computed in a single elimination pass.
type MultiMetricStats struct {
	Probability   float64
	MeanLatencyMS float64
	MeanHops      float64
	MeanTokenCost float64
	MeanSurprisal float64
}

// MultiMetricSummary holds the 4-channel reduced boundary metrics aligned to
// Workflow.BoundaryStates.
type MultiMetricSummary struct {
	BoundaryStates    graph.CapturingStates
	Stats             [][]MultiMetricStats
	EliminationPasses int
}

// At looks up the reduced MultiMetricStats from source boundary state to target boundary state.
func (s MultiMetricSummary) At(from, to graph.NodeID) (MultiMetricStats, bool) {
	r, c := findBoundaryPair(s.BoundaryStates, from, to)
	if r < 0 || c < 0 || r >= len(s.Stats) || c >= len(s.Stats[r]) {
		return MultiMetricStats{}, false
	}
	return s.Stats[r][c], true
}

// AnalyzeRetryLoop folds all internal agent steps and retry loops onto
// workflow.BoundaryStates in a single pass via [semiring.SecondOrderExpectation],
// returning exact completion probability, mean latency, and latency standard deviation.
func AnalyzeRetryLoop(ctx context.Context, workflow Workflow) (RetryLoopSummary, error) {
	edges := make([]reducer.SemiringEdge[semiring.SecondOrderExpectationValue], len(workflow.Transitions))
	for i, tr := range workflow.Transitions {
		edges[i] = reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
			SourceNode: tr.From,
			TargetNode: tr.To,
			Weight:     semiring.NewSecondOrderEdge(tr.Probability, tr.LatencyMS, tr.LatencyMS),
		}
	}
	sg := reducer.SemiringGraph[semiring.SecondOrderExpectationValue]{
		CapturingStates: workflow.BoundaryStates,
		Edges:           edges,
		Subdomains:      workflow.Subdomains,
	}

	var (
		res reducer.SemiringReductionResult[semiring.SecondOrderExpectationValue]
		err error
	)
	if len(workflow.Subdomains) > 0 {
		res, err = reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.SecondOrderExpectation{}, sg, reducer.SecondOrderExpectationGuard())
	} else {
		res, err = reducer.ReduceSemiringToCapturingStates(ctx, semiring.SecondOrderExpectation{}, sg, reducer.SecondOrderExpectationGuard())
	}
	if err != nil {
		return RetryLoopSummary{}, err
	}

	m := len(res.CapturingStates)
	stats := make([][]OutcomeStats, m)
	for i := range m {
		stats[i] = make([]OutcomeStats, m)
		for j := range m {
			v := res.Values[i][j]
			variance := v.Variance()
			stats[i][j] = OutcomeStats{
				Probability:        v.Probability(),
				MeanLatencyMS:      v.MeanFirst(),
				VarianceLatencyMS2: variance,
				StdDevLatencyMS:    math.Sqrt(variance),
			}
		}
	}
	return RetryLoopSummary{
		BoundaryStates:    res.CapturingStates,
		Stats:             stats,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

// AnalyzeMultiMetric folds all internal agent steps onto workflow.BoundaryStates
// in a single pass via [semiring.VectorDual4], simultaneously measuring completion
// probability, mean latency, mean hops, mean token cost, and mean surprisal.
func AnalyzeMultiMetric(ctx context.Context, workflow Workflow) (MultiMetricSummary, error) {
	edges := make([]reducer.SemiringEdge[semiring.VectorDual4Value[float64]], len(workflow.Transitions))
	for i, tr := range workflow.Transitions {
		p := tr.Probability
		var derivs [4]float64
		if p != 0.0 {
			derivs = [4]float64{p * tr.LatencyMS, p * tr.Hops, p * tr.TokenCost, p * tr.Surprisal}
		}
		edges[i] = reducer.SemiringEdge[semiring.VectorDual4Value[float64]]{
			SourceNode: tr.From,
			TargetNode: tr.To,
			Weight:     semiring.VectorDual4Value[float64]{Primary: p, Derivatives: derivs},
		}
	}
	sg := reducer.SemiringGraph[semiring.VectorDual4Value[float64]]{
		CapturingStates: workflow.BoundaryStates,
		Edges:           edges,
		Subdomains:      workflow.Subdomains,
	}
	rig := semiring.VectorDual4[float64]{Base: semiring.SumProduct{}}

	var (
		res reducer.SemiringReductionResult[semiring.VectorDual4Value[float64]]
		err error
	)
	if len(workflow.Subdomains) > 0 {
		res, err = reducer.ReduceSemiringAcrossSubdomains(ctx, rig, sg, reducer.VectorDual4SumProductGuard())
	} else {
		res, err = reducer.ReduceSemiringToCapturingStates(ctx, rig, sg, reducer.VectorDual4SumProductGuard())
	}
	if err != nil {
		return MultiMetricSummary{}, err
	}

	m := len(res.CapturingStates)
	stats := make([][]MultiMetricStats, m)
	for i := range m {
		stats[i] = make([]MultiMetricStats, m)
		for j := range m {
			v := res.Values[i][j]
			p := v.Primary
			if p == 0.0 {
				continue
			}
			stats[i][j] = MultiMetricStats{
				Probability:   p,
				MeanLatencyMS: v.Derivatives[0] / p,
				MeanHops:      v.Derivatives[1] / p,
				MeanTokenCost: v.Derivatives[2] / p,
				MeanSurprisal: v.Derivatives[3] / p,
			}
		}
	}
	return MultiMetricSummary{
		BoundaryStates:    res.CapturingStates,
		Stats:             stats,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

func findBoundaryPair(states graph.CapturingStates, from, to graph.NodeID) (int, int) {
	r, c := -1, -1
	for i, id := range states {
		if id == from {
			r = i
		}
		if id == to {
			c = i
		}
	}
	return r, c
}

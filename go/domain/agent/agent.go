package agent

import (
	"context"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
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
	return reducer.Result[OutcomeStats]{CapturingStates: s.BoundaryStates, Values: s.Stats}.At(from, to)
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
	return reducer.Result[MultiMetricStats]{CapturingStates: s.BoundaryStates, Values: s.Stats}.At(from, to)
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
	res, err := NewRetryLoopSolver().Reduce(ctx, RetryLoopGraph{
		CapturingStates: workflow.BoundaryStates,
		Edges:           edges,
		Subdomains:      workflow.Subdomains,
	})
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
		for _, metric := range [4]float64{tr.LatencyMS, tr.Hops, tr.TokenCost, tr.Surprisal} {
			if !(math.Abs(metric) < math.Inf(1)) {
				return MultiMetricSummary{}, fmt.Errorf("transition (%d -> %d) has non-finite metric %v", tr.From, tr.To, metric)
			}
		}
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
	res, err := NewMultiMetricSolver().Reduce(ctx, MultiMetricGraph{
		CapturingStates: workflow.BoundaryStates,
		Edges:           edges,
		Subdomains:      workflow.Subdomains,
	})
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

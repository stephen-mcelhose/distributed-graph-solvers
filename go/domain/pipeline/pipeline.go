package pipeline

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// ServiceStep models one directed transition between pipeline stages (for example,
// Cache -> DB on a miss, or DB -> DB on a lock retry) with its branching probability,
// per-step latency in milliseconds, and symbolic LineageTag for provenance tracing.
type ServiceStep struct {
	From        graph.NodeID
	To          graph.NodeID
	Probability float64
	LatencyMS   float64
	LineageTag  string
}

// Pipeline defines a service or data pipeline with retained BoundaryStates
// (e.g., API ingress and Response egress) and optional Subdomains for parallel
// scatter-gather reduction.
type Pipeline struct {
	BoundaryStates graph.CapturingStates
	Steps          []ServiceStep
	Subdomains     map[graph.NodeID]graph.SubdomainID
}

// SLADwellStats summarizes the reduced completion probability and conditional
// expected SLA dwell time (in milliseconds) between two boundary states.
type SLADwellStats struct {
	CompletionProbability float64
	MeanDwellMS           float64
}

// SLADwellSummary holds the reduced M×M boundary SLA dwell-time matrix aligned
// strictly to Pipeline.BoundaryStates.
type SLADwellSummary struct {
	BoundaryStates    graph.CapturingStates
	Stats             [][]SLADwellStats
	EliminationPasses int
}

// At looks up the reduced [SLADwellStats] from source boundary state to target boundary state.
func (s SLADwellSummary) At(from, to graph.NodeID) (SLADwellStats, bool) {
	return reducer.Result[SLADwellStats]{CapturingStates: s.BoundaryStates, Values: s.Stats}.At(from, to)
}

// LineageSummary holds the reduced M×M symbolic provenance expressions aligned
// strictly to Pipeline.BoundaryStates.
type LineageSummary struct {
	BoundaryStates    graph.CapturingStates
	Expressions       [][]string
	EliminationPasses int
}

// Lineage looks up the symbolic dependency lineage expression from source to target
// ("0" when no path connects them).
func (s LineageSummary) Lineage(from, to graph.NodeID) (string, bool) {
	return reducer.Result[string]{CapturingStates: s.BoundaryStates, Values: s.Expressions}.At(from, to)
}

// AnalyzeSLADwellTime folds all internal pipeline stages and retry loops onto
// p.BoundaryStates in a single pass via [semiring.Expectation] guarded by
// [reducer.ExpectationGuard], returning exact completion probability and
// conditional expected SLA dwell time in milliseconds.
func AnalyzeSLADwellTime(ctx context.Context, p Pipeline) (SLADwellSummary, error) {
	if ctx == nil {
		return SLADwellSummary{}, errors.New("context must not be nil")
	}
	edges := make([]reducer.SemiringEdge[semiring.ExpectationValue], len(p.Steps))
	for i, step := range p.Steps {
		if !(step.Probability >= 0.0 && step.Probability < math.Inf(1)) {
			return SLADwellSummary{}, fmt.Errorf("step (%d -> %d) has invalid probability %v", step.From, step.To, step.Probability)
		}
		if !(math.Abs(step.LatencyMS) < math.Inf(1)) {
			return SLADwellSummary{}, fmt.Errorf("step (%d -> %d) has non-finite latency %v", step.From, step.To, step.LatencyMS)
		}
		edges[i] = reducer.SemiringEdge[semiring.ExpectationValue]{
			SourceNode: step.From,
			TargetNode: step.To,
			Weight:     semiring.NewExpectationEdge(step.Probability, step.LatencyMS),
		}
	}

	res, err := NewSLADwellSolver().Reduce(ctx, SLADwellGraph{
		CapturingStates: p.BoundaryStates,
		Edges:           edges,
		Subdomains:      p.Subdomains,
	})
	if err != nil {
		return SLADwellSummary{}, err
	}

	m := len(res.CapturingStates)
	stats := make([][]SLADwellStats, m)
	for i := range m {
		stats[i] = make([]SLADwellStats, m)
		for j := range m {
			v := res.Values[i][j]
			stats[i][j] = SLADwellStats{
				CompletionProbability: v.Probability,
				MeanDwellMS:           v.ConditionalMean(),
			}
		}
	}
	return SLADwellSummary{
		BoundaryStates:    res.CapturingStates,
		Stats:             stats,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

// TraceDependencyLineage folds all active internal pipeline stages (steps with
// Probability > 0) onto p.BoundaryStates via [semiring.Provenance], returning
// the exact symbolic dependency expression showing every service combination
// that can contribute to a boundary response.
//
// Active steps MUST supply a non-empty LineageTag distinct from the reserved
// absent-path sentinel "0".
func TraceDependencyLineage(ctx context.Context, p Pipeline) (LineageSummary, error) {
	if ctx == nil {
		return LineageSummary{}, errors.New("context must not be nil")
	}
	edges := make([]reducer.SemiringEdge[string], 0, len(p.Steps))
	for _, step := range p.Steps {
		if !(step.Probability >= 0.0 && step.Probability < math.Inf(1)) {
			return LineageSummary{}, fmt.Errorf("step (%d -> %d) has invalid probability %v", step.From, step.To, step.Probability)
		}
		if step.Probability == 0.0 {
			continue
		}
		if step.LineageTag == "" || step.LineageTag == "0" {
			return LineageSummary{}, fmt.Errorf("active step (%d -> %d) must have a non-empty LineageTag distinct from %q", step.From, step.To, "0")
		}
		edges = append(edges, reducer.SemiringEdge[string]{
			SourceNode: step.From,
			TargetNode: step.To,
			Weight:     step.LineageTag,
		})
	}

	var solver LineageSolver
	res, err := solver.Reduce(ctx, LineageGraph{
		CapturingStates: p.BoundaryStates,
		Edges:           edges,
		Subdomains:      p.Subdomains,
	})
	if err != nil {
		return LineageSummary{}, err
	}

	return LineageSummary{
		BoundaryStates:    res.CapturingStates,
		Expressions:       res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

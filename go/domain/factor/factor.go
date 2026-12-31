package factor

import (
	"context"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// Potential represents a non-negative pairwise factor potential φ(From, To) >= 0.
type Potential struct {
	From  graph.NodeID
	To    graph.NodeID
	Value float64
}

// FactorGraph defines a pairwise factor graph with retained SeparatorStates
// (CapturingStates) and optional Zones (Subdomains) for parallel marginalization.
type FactorGraph struct {
	SeparatorStates graph.CapturingStates
	Potentials      []Potential
	Zones           map[graph.NodeID]graph.SubdomainID
}

// MarginalTable holds the marginalized M×M potential table on SeparatorStates.
type MarginalTable struct {
	SeparatorStates   graph.CapturingStates
	Values            [][]float64
	EliminationPasses int
}

// At looks up the marginalized potential between src and dst separator states.
func (t MarginalTable) At(src, dst graph.NodeID) (float64, bool) {
	return reducer.Result[float64]{CapturingStates: t.SeparatorStates, Values: t.Values}.At(src, dst)
}

// MarginalizeInterior eliminates all interior state assignments in fg using
// [semiring.SumProduct] (+, ×) and returns the exact unnormalized [MarginalTable]
// over SeparatorStates:
//
//	S = A + B * (I - D)^-1 * C
//
// All factor potentials MUST be finite and non-negative (>= 0.0), and internal
// sub-blocks must be acyclic or strictly convergent (spectral radius < 1).
func MarginalizeInterior(ctx context.Context, fg FactorGraph) (MarginalTable, error) {
	if err := validatePotentials(fg.Potentials); err != nil {
		return MarginalTable{}, err
	}
	res, err := NewMarginalizeSolver().Reduce(ctx, buildFactorSemiringGraph(fg))
	if err != nil {
		return MarginalTable{}, err
	}
	return MarginalTable{
		SeparatorStates:   res.CapturingStates,
		Values:            res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

func validatePotentials(potentials []Potential) error {
	for _, p := range potentials {
		if !(0.0 <= p.Value && p.Value < math.Inf(1)) {
			return fmt.Errorf("potential (%d -> %d) must be finite and non-negative, got %v", p.From, p.To, p.Value)
		}
	}
	return nil
}

func buildFactorSemiringGraph(fg FactorGraph) reducer.SemiringGraph[float64] {
	edges := make([]reducer.SemiringEdge[float64], len(fg.Potentials))
	for i, p := range fg.Potentials {
		edges[i] = reducer.SemiringEdge[float64]{
			SourceNode: p.From,
			TargetNode: p.To,
			Weight:     p.Value,
		}
	}
	return PotentialGraph{
		CapturingStates: fg.SeparatorStates,
		Edges:           edges,
		Subdomains:      fg.Zones,
	}
}

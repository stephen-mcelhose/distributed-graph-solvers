package reducer

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// NegativeCycleError is returned when tropical_min_plus elimination encounters
// a negative-weight cycle strictly inside eliminated internal nodes Y.
type NegativeCycleError struct {
	PivotNodes  []graph.NodeID
	CycleWeight float64
}

// Error implements the error interface.
func (e *NegativeCycleError) Error() string {
	return fmt.Sprintf(
		"negative-weight cycle detected on internal pivot %v: cycle_weight=%g",
		e.PivotNodes,
		e.CycleWeight,
	)
}

func reduceTropicalToCapturingStates(
	ctx context.Context,
	systemGraph graph.SystemGraph,
) (graph.BoundaryOperator, error) {
	sg := toTropicalSemiringGraph(systemGraph)
	res, err := ReduceSemiringToCapturingStates(ctx, semiring.TropicalMinPlus{}, sg, TropicalMinPlusGuard())
	if err != nil {
		return graph.BoundaryOperator{}, err
	}
	return graph.BoundaryOperator{
		DatasetID:         systemGraph.DatasetID,
		OperatorFamily:    systemGraph.OperatorFamily,
		CapturingStates:   res.CapturingStates,
		Values:            res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

func reduceTropicalAcrossSubdomainsWithAudit(
	ctx context.Context,
	systemGraph graph.SystemGraph,
) (graph.BoundaryOperator, error) {
	backdoorEdges, err := auditSubdomainBoundaries(systemGraph)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}
	if len(backdoorEdges) > 0 {
		return graph.BoundaryOperator{}, &BackdoorEdgesError{Edges: backdoorEdges}
	}

	sg := toTropicalSemiringGraph(systemGraph)
	res, err := ReduceSemiringAcrossSubdomains(ctx, semiring.TropicalMinPlus{}, sg, TropicalMinPlusGuard())
	if err != nil {
		return graph.BoundaryOperator{}, err
	}
	return graph.BoundaryOperator{
		DatasetID:         systemGraph.DatasetID,
		OperatorFamily:    systemGraph.OperatorFamily,
		CapturingStates:   res.CapturingStates,
		Values:            res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

func toTropicalSemiringGraph(systemGraph graph.SystemGraph) SemiringGraph[float64] {
	edges := make([]SemiringEdge[float64], len(systemGraph.Edges))
	for i, e := range systemGraph.Edges {
		edges[i] = SemiringEdge[float64]{
			SourceNode: e.SourceNode,
			TargetNode: e.TargetNode,
			Weight:     e.Weight,
		}
	}
	return SemiringGraph[float64]{
		CapturingStates: systemGraph.CapturingStates,
		Edges:           edges,
		Subdomains:      systemGraph.Subdomains,
	}
}

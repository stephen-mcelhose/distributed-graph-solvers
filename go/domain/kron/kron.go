package kron

import (
	"context"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// Line represents an undirected passive transmission line between From and To
// with positive scalar admittance (conductance) y > 0.
type Line struct {
	From       graph.NodeID
	To         graph.NodeID
	Admittance float64
}

// Grid defines an electrical network with retained BoundaryBuses (CapturingStates)
// and optional Zones (Subdomains) for parallel scatter-gather Kron reduction.
type Grid struct {
	BoundaryBuses graph.CapturingStates
	Lines         []Line
	Zones         map[graph.NodeID]graph.SubdomainID
}

// ReducedCircuit holds the Kron-reduced nodal admittance (Laplacian) matrix
// Y_red aligned strictly to BoundaryBuses order.
type ReducedCircuit struct {
	BoundaryBuses     graph.CapturingStates
	AdmittanceMatrix  [][]float64
	EliminationPasses int
}

// At looks up entry (from, to) of the Kron-reduced Laplacian Y_red.
func (c ReducedCircuit) At(from, to graph.NodeID) (float64, bool) {
	r, col := -1, -1
	for i, id := range c.BoundaryBuses {
		if id == from {
			r = i
		}
		if id == to {
			col = i
		}
	}
	if r < 0 || col < 0 || r >= len(c.AdmittanceMatrix) || col >= len(c.AdmittanceMatrix[r]) {
		return 0, false
	}
	return c.AdmittanceMatrix[r][col], true
}

// EffectiveAdmittance returns the equivalent direct line admittance -Y_red[from, to]
// synthesized between two distinct boundary buses.
func (c ReducedCircuit) EffectiveAdmittance(from, to graph.NodeID) (float64, bool) {
	if from == to {
		return 0, false
	}
	val, ok := c.At(from, to)
	if !ok {
		return 0, false
	}
	return -val, true
}

// ReduceGrid builds the symmetric weighted graph Laplacian Y from grid.Lines
// via [graph.BuildWeightedLaplacian] and computes the exact Kron-reduced nodal
// admittance matrix on BoundaryBuses via [reducer.StateReducer]:
//
//	Y_red = Y_aa - Y_ab * Y_bb^-1 * Y_ba
//
// Lines MUST connect distinct buses with finite, strictly positive admittances (> 0).
func ReduceGrid(
	ctx context.Context,
	grid Grid,
	policy reducer.ConditioningPolicy,
) (ReducedCircuit, error) {
	sysGraph, err := graph.BuildWeightedLaplacian(grid.BoundaryBuses, toUndirectedEdges(grid.Lines), grid.Zones)
	if err != nil {
		return ReducedCircuit{}, err
	}
	stateReducer, err := reducer.NewStateReducer(policy)
	if err != nil {
		return ReducedCircuit{}, err
	}

	var op graph.BoundaryOperator
	if len(grid.Zones) > 0 {
		op, err = stateReducer.ReduceAcrossSubdomains(ctx, sysGraph)
	} else {
		op, err = stateReducer.ReduceToCapturingStates(ctx, sysGraph)
	}
	if err != nil {
		return ReducedCircuit{}, err
	}
	return ReducedCircuit{
		BoundaryBuses:     op.CapturingStates,
		AdmittanceMatrix:  op.Values,
		EliminationPasses: op.EliminationPasses,
	}, nil
}

func toUndirectedEdges(lines []Line) []graph.UndirectedEdge {
	edges := make([]graph.UndirectedEdge, len(lines))
	for i, line := range lines {
		edges[i] = graph.UndirectedEdge{
			NodeA:  line.From,
			NodeB:  line.To,
			Weight: line.Admittance,
		}
	}
	return edges
}

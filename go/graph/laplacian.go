package graph

import (
	"fmt"
	"math"
)

// UndirectedEdge represents a symmetric coupling between NodeA and NodeB with
// strictly positive scalar weight (conductance, stiffness, or diffusivity).
type UndirectedEdge struct {
	NodeA  NodeID
	NodeB  NodeID
	Weight float64
}

// BuildWeightedLaplacian assembles the symmetric weighted graph Laplacian
// L = D - W as a [SystemGraph] declared under [OperatorFamilyEquilibrium]:
//
//	L[i, i] = sum_{j != i} w_ij
//	L[i, j] = -w_ij               (i != j)
//
// Every edge MUST connect distinct nodes (NodeA != NodeB) with a finite,
// strictly positive weight (> 0). The resulting operator is symmetric with zero
// row and column sums, making its internal sub-block L_bb positive definite
// whenever every internal component connects to at least one CapturingState.
func BuildWeightedLaplacian(
	capturingStates CapturingStates,
	edges []UndirectedEdge,
	subdomains map[NodeID]SubdomainID,
) (SystemGraph, error) {
	laplacianEdges := make([]Edge, 0, len(edges)*4)
	for _, e := range edges {
		if e.NodeA == e.NodeB {
			return SystemGraph{}, fmt.Errorf("undirected edge (%d <-> %d) cannot be a self-loop", e.NodeA, e.NodeB)
		}
		if !(e.Weight > 0.0) || math.IsInf(e.Weight, 1) {
			return SystemGraph{}, fmt.Errorf(
				"undirected edge (%d <-> %d) must have finite positive weight, got %v",
				e.NodeA, e.NodeB, e.Weight,
			)
		}
		w := e.Weight
		laplacianEdges = append(laplacianEdges,
			Edge{SourceNode: e.NodeA, TargetNode: e.NodeA, Weight: w},
			Edge{SourceNode: e.NodeB, TargetNode: e.NodeB, Weight: w},
			Edge{SourceNode: e.NodeA, TargetNode: e.NodeB, Weight: -w},
			Edge{SourceNode: e.NodeB, TargetNode: e.NodeA, Weight: -w},
		)
	}
	return SystemGraph{
		OperatorFamily:  OperatorFamilyEquilibrium,
		CapturingStates: capturingStates,
		Edges:           laplacianEdges,
		Subdomains:      subdomains,
	}, nil
}

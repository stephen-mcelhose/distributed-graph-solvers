package kron

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// SensitivityResult holds both the Kron-reduced nodal admittance matrix Y_red and
// its exact first-order partial derivative d(Y_red)/d(y_target) with respect to a
// single transmission line's admittance, computed in one forward-mode autodiff pass.
type SensitivityResult struct {
	Circuit           ReducedCircuit
	SensitivityMatrix [][]float64
}

// SensitivityAt looks up d(Y_red[from, to])/d(y_target) aligned to Circuit.BoundaryBuses.
func (s SensitivityResult) SensitivityAt(from, to graph.NodeID) (float64, bool) {
	r, col := -1, -1
	for i, id := range s.Circuit.BoundaryBuses {
		if id == from {
			r = i
		}
		if id == to {
			col = i
		}
	}
	if r < 0 || col < 0 || r >= len(s.SensitivityMatrix) || col >= len(s.SensitivityMatrix[r]) {
		return 0, false
	}
	return s.SensitivityMatrix[r][col], true
}

// EffectiveAdmittanceSensitivity returns d(y_eff[from, to])/d(y_target) =
// -d(Y_red[from, to])/d(y_target) between two distinct boundary buses.
func (s SensitivityResult) EffectiveAdmittanceSensitivity(from, to graph.NodeID) (float64, bool) {
	if from == to {
		return 0, false
	}
	val, ok := s.SensitivityAt(from, to)
	if !ok {
		return 0, false
	}
	return -val, true
}

// ReduceGridWithSensitivity computes both the Kron-reduced Laplacian Y_red and its
// exact partial derivative d(Y_red)/d(y_target) with respect to the undirected line
// connecting (targetFrom, targetTo) in a single elimination pass via forward-mode
// automatic differentiation over Dual(LinearField).
//
// Internally, this shifts the weighted Laplacian Y and unit line-derivative dY into
// Fundamental Form M(ε) = (I - Y) + ε(-dY), reduces via [reducer.DualLinearFieldGuard],
// and recovers Y_red = I - S.Primary and d(Y_red)/d(y) = -S.Derivative.
func ReduceGridWithSensitivity(
	ctx context.Context,
	grid Grid,
	targetFrom, targetTo graph.NodeID,
) (SensitivityResult, error) {
	if targetFrom == targetTo {
		return SensitivityResult{}, errors.New("target line endpoints must be distinct")
	}
	sysGraph, err := graph.BuildWeightedLaplacian(grid.BoundaryBuses, toUndirectedEdges(grid.Lines), grid.Zones)
	if err != nil {
		return SensitivityResult{}, err
	}
	if !hasUndirectedLine(grid.Lines, targetFrom, targetTo) {
		return SensitivityResult{}, fmt.Errorf("target line (%d <-> %d) not found in grid", targetFrom, targetTo)
	}

	// Collect unique nodes so every diagonal receives the Fundamental Form +1.0 shift.
	nodeSet := make(map[graph.NodeID]struct{}, len(sysGraph.CapturingStates)+len(sysGraph.Edges))
	for _, id := range sysGraph.CapturingStates {
		nodeSet[id] = struct{}{}
	}
	for _, e := range sysGraph.Edges {
		nodeSet[e.SourceNode] = struct{}{}
		nodeSet[e.TargetNode] = struct{}{}
	}
	allNodes := make([]graph.NodeID, 0, len(nodeSet))
	for id := range nodeSet {
		allNodes = append(allNodes, id)
	}
	slices.Sort(allNodes)

	// Build M(ε) = (I - Y) + ε(-dY). Duplicate edges are accumulated by workingMatrix.
	dualEdges := make([]reducer.SemiringEdge[semiring.DualValue[float64]], 0, len(sysGraph.Edges)+len(allNodes)+4)
	for _, id := range allNodes {
		dualEdges = append(dualEdges, reducer.SemiringEdge[semiring.DualValue[float64]]{
			SourceNode: id,
			TargetNode: id,
			Weight:     semiring.DualValue[float64]{Primary: 1.0, Derivative: 0.0},
		})
	}
	for _, e := range sysGraph.Edges {
		dualEdges = append(dualEdges, reducer.SemiringEdge[semiring.DualValue[float64]]{
			SourceNode: e.SourceNode,
			TargetNode: e.TargetNode,
			Weight:     semiring.DualValue[float64]{Primary: -e.Weight, Derivative: 0.0},
		})
	}
	// Unit derivative -dY for undirected line (u, v): -1 on (u,u), (v,v) and +1 on (u,v), (v,u).
	dualEdges = append(dualEdges,
		reducer.SemiringEdge[semiring.DualValue[float64]]{SourceNode: targetFrom, TargetNode: targetFrom, Weight: semiring.DualValue[float64]{Derivative: -1.0}},
		reducer.SemiringEdge[semiring.DualValue[float64]]{SourceNode: targetTo, TargetNode: targetTo, Weight: semiring.DualValue[float64]{Derivative: -1.0}},
		reducer.SemiringEdge[semiring.DualValue[float64]]{SourceNode: targetFrom, TargetNode: targetTo, Weight: semiring.DualValue[float64]{Derivative: 1.0}},
		reducer.SemiringEdge[semiring.DualValue[float64]]{SourceNode: targetTo, TargetNode: targetFrom, Weight: semiring.DualValue[float64]{Derivative: 1.0}},
	)

	sg := reducer.SemiringGraph[semiring.DualValue[float64]]{
		CapturingStates: sysGraph.CapturingStates,
		Edges:           dualEdges,
		Subdomains:      sysGraph.Subdomains,
	}
	kronAutodiff := semiring.Dual[float64]{Base: semiring.LinearField{}}

	var res reducer.SemiringReductionResult[semiring.DualValue[float64]]
	if len(grid.Zones) > 0 {
		res, err = reducer.ReduceSemiringAcrossSubdomains(ctx, kronAutodiff, sg, reducer.DualLinearFieldGuard())
	} else {
		res, err = reducer.ReduceSemiringToCapturingStates(ctx, kronAutodiff, sg, reducer.DualLinearFieldGuard())
	}
	if err != nil {
		return SensitivityResult{}, err
	}

	m := len(res.CapturingStates)
	yRed := make([][]float64, m)
	dYRed := make([][]float64, m)
	for i := range m {
		yRed[i] = make([]float64, m)
		dYRed[i] = make([]float64, m)
		for j := range m {
			eye := 0.0
			if i == j {
				eye = 1.0
			}
			yRed[i][j] = eye - res.Values[i][j].Primary
			dYRed[i][j] = -res.Values[i][j].Derivative
		}
	}

	return SensitivityResult{
		Circuit: ReducedCircuit{
			BoundaryBuses:     res.CapturingStates,
			AdmittanceMatrix:  yRed,
			EliminationPasses: res.EliminationPasses,
		},
		SensitivityMatrix: dYRed,
	}, nil
}

func hasUndirectedLine(lines []Line, a, b graph.NodeID) bool {
	for _, line := range lines {
		if (line.From == a && line.To == b) || (line.From == b && line.To == a) {
			return true
		}
	}
	return false
}

package reducer

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// NegativeCycleError is returned when Experimental tropical_min_plus elimination
// encounters a negative-weight cycle strictly inside eliminated internal nodes Y.
type NegativeCycleError struct {
	PivotNodes  []graph.NodeID
	CycleWeight float64
}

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
	partition, err := partitionIntoCapturingAndInternalNodes(systemGraph)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	workingMatrix := indexTropicalSystemGraph(systemGraph, partition)

	outcome, err := eliminateTropicalInternalNodes(ctx, workingMatrix, partition.internalNodes)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	return graph.BoundaryOperator{
		DatasetID:         systemGraph.DatasetID,
		OperatorFamily:    systemGraph.OperatorFamily,
		CapturingStates:   partition.capturingStates,
		Values:            projectOntoCapturingStates(outcome.matrix, partition.capturingStates),
		EliminationPasses: outcome.passes,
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

	subdomainJobs, err := splitIntoIndependentTropicalSubdomains(systemGraph)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	subdomainUpdates, err := scatterTropicalSubdomainEliminations(ctx, subdomainJobs)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	return gatherTropicalSubdomainUpdates(systemGraph, subdomainUpdates), nil
}

func indexTropicalSystemGraph(
	systemGraph graph.SystemGraph,
	partition partitionedNodes,
) flatWorkingMatrix {
	totalNodes := len(partition.capturingStates) + len(partition.internalNodes)
	allNodes := make([]graph.NodeID, 0, totalNodes)
	allNodes = append(allNodes, partition.capturingStates...)
	allNodes = append(allNodes, partition.internalNodes...)

	indexByNode := make(map[graph.NodeID]int, totalNodes)
	for i, nodeID := range allNodes {
		indexByNode[nodeID] = i
	}

	values := make([]float64, totalNodes*totalNodes)
	for i := range values {
		values[i] = math.Inf(1)
	}
	// Under (min, +), parallel edges combine via min, and 0.0 is a real zero-cost edge.
	for _, edge := range systemGraph.Edges {
		rowIdx := indexByNode[edge.SourceNode]
		colIdx := indexByNode[edge.TargetNode]
		idx := rowIdx*totalNodes + colIdx
		values[idx] = min(values[idx], edge.Weight)
	}

	return flatWorkingMatrix{
		nodes:       allNodes,
		stride:      totalNodes,
		activeCount: totalNodes,
		values:      values,
	}
}

func eliminateTropicalInternalNodes(
	ctx context.Context,
	workingMatrix flatWorkingMatrix,
	internalNodes []graph.NodeID,
) (eliminationOutcome, error) {
	remaining := len(internalNodes)
	passes := 0

	for remaining >= 2 {
		if err := ctx.Err(); err != nil {
			return eliminationOutcome{}, err
		}
		if err := eliminateTropicalPivotPairInPlace(&workingMatrix); err != nil {
			return eliminationOutcome{}, err
		}
		remaining -= 2
		passes++
	}

	if remaining == 1 {
		if err := ctx.Err(); err != nil {
			return eliminationOutcome{}, err
		}
		if err := eliminateTropicalScalarPivotInPlace(&workingMatrix); err != nil {
			return eliminationOutcome{}, err
		}
		passes++
	}

	return eliminationOutcome{
		matrix: workingMatrix,
		passes: passes,
	}, nil
}

// eliminateTropicalPivotPairInPlace eliminates the trailing 2x2 internal block
// (p0, p1) via closed-form tropical Kleene-star closure D* (block Floyd-Warshall).
// When no negative self-loop or 2-cycle exists, D* = [[0, p01], [p10, 0]].
func eliminateTropicalPivotPairInPlace(matrix *flatWorkingMatrix) error {
	p0 := matrix.activeCount - 2
	p1 := matrix.activeCount - 1
	stride := matrix.stride
	vals := matrix.values

	p00 := vals[p0*stride+p0]
	p01 := vals[p0*stride+p1]
	p10 := vals[p1*stride+p0]
	p11 := vals[p1*stride+p1]

	if p00 < 0.0 {
		return &NegativeCycleError{
			PivotNodes:  []graph.NodeID{matrix.nodes[p0]},
			CycleWeight: p00,
		}
	}
	if p11 < 0.0 {
		return &NegativeCycleError{
			PivotNodes:  []graph.NodeID{matrix.nodes[p1]},
			CycleWeight: p11,
		}
	}
	if cycleWeight := p01 + p10; cycleWeight < 0.0 {
		return &NegativeCycleError{
			PivotNodes:  []graph.NodeID{matrix.nodes[p0], matrix.nodes[p1]},
			CycleWeight: cycleWeight,
		}
	}

	nextActive := p0
	rowP0 := vals[p0*stride : p0*stride+nextActive]
	rowP1 := vals[p1*stride : p1*stride+nextActive]

	for row := range nextActive {
		rowOffset := row * stride
		b0 := vals[rowOffset+p0]
		b1 := vals[rowOffset+p1]
		if math.IsInf(b0, 1) && math.IsInf(b1, 1) {
			continue
		}
		via0 := min(b0, b1+p10)
		via1 := min(b1, b0+p01)
		destRow := vals[rowOffset : rowOffset+nextActive]
		for col := range nextActive {
			candidate := min(via0+rowP0[col], via1+rowP1[col])
			destRow[col] = min(destRow[col], candidate)
		}
	}

	matrix.activeCount = nextActive
	return nil
}

// eliminateTropicalScalarPivotInPlace eliminates the trailing 1x1 internal pivot
// p0 via a single Floyd-Warshall relaxation step.
func eliminateTropicalScalarPivotInPlace(matrix *flatWorkingMatrix) error {
	p0 := matrix.activeCount - 1
	stride := matrix.stride
	vals := matrix.values

	p00 := vals[p0*stride+p0]
	if p00 < 0.0 {
		return &NegativeCycleError{
			PivotNodes:  []graph.NodeID{matrix.nodes[p0]},
			CycleWeight: p00,
		}
	}

	rowP0 := vals[p0*stride : p0*stride+p0]
	for row := range p0 {
		rowOffset := row * stride
		b0 := vals[rowOffset+p0]
		if math.IsInf(b0, 1) {
			continue
		}
		destRow := vals[rowOffset : rowOffset+p0]
		for col := range p0 {
			destRow[col] = min(destRow[col], b0+rowP0[col])
		}
	}

	matrix.activeCount = p0
	return nil
}

func filterTropicalSubdomainEdges(
	edges []graph.Edge,
	subNodeSet map[graph.NodeID]struct{},
	capturingSet map[graph.NodeID]struct{},
) []graph.Edge {
	var subEdges []graph.Edge
	for _, edge := range edges {
		_, srcInSub := subNodeSet[edge.SourceNode]
		_, dstInSub := subNodeSet[edge.TargetNode]
		_, srcIsCap := capturingSet[edge.SourceNode]
		_, dstIsCap := capturingSet[edge.TargetNode]

		// Include B_k (X -> Y_k), C_k (Y_k -> X), and D_k (Y_k -> Y_k);
		// omit direct A (X -> X) so each job produces V_k = B_k + D_k* + C_k.
		if (srcInSub && dstInSub) || (srcIsCap && dstInSub) || (srcInSub && dstIsCap) {
			subEdges = append(subEdges, edge)
		}
	}
	return subEdges
}

func splitIntoIndependentTropicalSubdomains(systemGraph graph.SystemGraph) ([]subdomainJob, error) {
	partition, err := partitionIntoCapturingAndInternalNodes(systemGraph)
	if err != nil {
		return nil, err
	}

	capturingSet := make(map[graph.NodeID]struct{}, len(partition.capturingStates))
	for _, nodeID := range partition.capturingStates {
		capturingSet[nodeID] = struct{}{}
	}

	nodesBySubdomain := make(map[graph.SubdomainID][]graph.NodeID)
	for _, internalNode := range partition.internalNodes {
		subID := systemGraph.Subdomains[internalNode]
		nodesBySubdomain[subID] = append(nodesBySubdomain[subID], internalNode)
	}

	subdomainIDs := make([]graph.SubdomainID, 0, len(nodesBySubdomain))
	for subID := range nodesBySubdomain {
		subdomainIDs = append(subdomainIDs, subID)
	}
	slices.Sort(subdomainIDs)

	jobs := make([]subdomainJob, 0, len(subdomainIDs))
	for _, subID := range subdomainIDs {
		subInternal := nodesBySubdomain[subID]
		slices.Sort(subInternal)

		subNodeSet := make(map[graph.NodeID]struct{}, len(subInternal))
		for _, nodeID := range subInternal {
			subNodeSet[nodeID] = struct{}{}
		}

		subEdges := filterTropicalSubdomainEdges(systemGraph.Edges, subNodeSet, capturingSet)

		localGraph := graph.SystemGraph{
			DatasetID:       systemGraph.DatasetID,
			OperatorFamily:  systemGraph.OperatorFamily,
			CapturingStates: partition.capturingStates,
			Edges:           subEdges,
		}
		localPartition := partitionedNodes{
			capturingStates: partition.capturingStates,
			internalNodes:   subInternal,
		}

		jobs = append(jobs, subdomainJob{
			subdomainID:     subID,
			capturingStates: partition.capturingStates,
			internalNodes:   subInternal,
			workingMatrix:   indexTropicalSystemGraph(localGraph, localPartition),
		})
	}

	return jobs, nil
}

func scatterTropicalSubdomainEliminations(
	ctx context.Context,
	jobs []subdomainJob,
) ([]subdomainUpdate, error) {
	updates := make([]subdomainUpdate, len(jobs))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(max(1, runtime.GOMAXPROCS(0)))

	for idx, job := range jobs {
		group.Go(func() error {
			outcome, err := eliminateTropicalInternalNodes(groupCtx, job.workingMatrix, job.internalNodes)
			if err != nil {
				return fmt.Errorf("subdomain %q: %w", job.subdomainID, err)
			}
			updates[idx] = subdomainUpdate{
				subdomainID: job.subdomainID,
				deltas:      projectOntoCapturingStates(outcome.matrix, job.capturingStates),
				passes:      outcome.passes,
			}
			return nil
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}
	return updates, nil
}

func gatherTropicalSubdomainUpdates(
	systemGraph graph.SystemGraph,
	updates []subdomainUpdate,
) graph.BoundaryOperator {
	m := len(systemGraph.CapturingStates)
	capturingIndex := make(map[graph.NodeID]int, m)
	for i, nodeID := range systemGraph.CapturingStates {
		capturingIndex[nodeID] = i
	}

	values := make([][]float64, m)
	for i := range m {
		values[i] = make([]float64, m)
		for j := range m {
			values[i][j] = math.Inf(1)
		}
	}

	// Start from direct boundary-to-boundary edges A (X -> X).
	for _, edge := range systemGraph.Edges {
		r, rOK := capturingIndex[edge.SourceNode]
		c, cOK := capturingIndex[edge.TargetNode]
		if rOK && cOK {
			values[r][c] = min(values[r][c], edge.Weight)
		}
	}

	// Gather S = min(A, V_1, ..., V_K).
	totalPasses := 0
	for _, update := range updates {
		totalPasses += update.passes
		for r := range m {
			for c := range m {
				values[r][c] = min(values[r][c], update.deltas[r][c])
			}
		}
	}

	return graph.BoundaryOperator{
		DatasetID:         systemGraph.DatasetID,
		OperatorFamily:    systemGraph.OperatorFamily,
		CapturingStates:   slices.Clone(systemGraph.CapturingStates),
		Values:            values,
		EliminationPasses: totalPasses,
	}
}

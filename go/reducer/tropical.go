package reducer

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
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
) workingMatrix[float64] {
	totalNodes := len(partition.capturingStates) + len(partition.internalNodes)
	allNodes := make([]graph.NodeID, 0, totalNodes)
	allNodes = append(allNodes, partition.capturingStates...)
	allNodes = append(allNodes, partition.internalNodes...)

	indexByNode := make(map[graph.NodeID]int, totalNodes)
	for i, nodeID := range allNodes {
		indexByNode[nodeID] = i
	}

	mat := newWorkingMatrix(allNodes, math.Inf(1))
	// Under (min, +), parallel edges combine via min, and 0.0 is a real zero-cost edge.
	for _, edge := range systemGraph.Edges {
		rowIdx := indexByNode[edge.SourceNode]
		colIdx := indexByNode[edge.TargetNode]
		mat.Accumulate(rowIdx, colIdx, edge.Weight, semiring.TropicalMinPlus{})
	}
	return mat
}

func eliminateTropicalInternalNodes(
	ctx context.Context,
	matrix workingMatrix[float64],
	internalNodes []graph.NodeID,
) (eliminationOutcome, error) {
	remaining := len(internalNodes)
	passes := 0

	for remaining >= 2 {
		if err := ctx.Err(); err != nil {
			return eliminationOutcome{}, err
		}
		if err := eliminateTropicalPivotPairInPlace(&matrix); err != nil {
			return eliminationOutcome{}, err
		}
		remaining -= 2
		passes++
	}

	if remaining == 1 {
		if err := ctx.Err(); err != nil {
			return eliminationOutcome{}, err
		}
		if err := eliminateTropicalScalarPivotInPlace(&matrix); err != nil {
			return eliminationOutcome{}, err
		}
		passes++
	}

	return eliminationOutcome{
		matrix: matrix,
		passes: passes,
	}, nil
}

// eliminateTropicalPivotPairInPlace checks for negative self-loops and 2-cycles on
// the trailing 2×2 internal block (p0, p1), then delegates to the generic Star2x2 reducer.
func eliminateTropicalPivotPairInPlace(matrix *workingMatrix[float64]) error {
	p0 := matrix.activeCount - 2
	p1 := matrix.activeCount - 1
	stride := matrix.stride
	vals := matrix.values

	p00 := vals[p0*stride+p0]
	p01 := vals[p0*stride+p1]
	p10 := vals[p1*stride+p0]
	p11 := vals[p1*stride+p1]

	if err := checkTropicalMinPlusPivotPair(
		matrix.nodes[p0],
		matrix.nodes[p1],
		p00, p01, p10, p11,
	); err != nil {
		return err
	}

	eliminateSemiringPivotPairInPlace(matrix, semiring.TropicalMinPlus{}, isTropicalZero)
	return nil
}

// eliminateTropicalScalarPivotInPlace checks for a negative self-loop on the trailing
// 1×1 internal pivot p0, then delegates to the generic scalar Kleene reducer.
func eliminateTropicalScalarPivotInPlace(matrix *workingMatrix[float64]) error {
	p0 := matrix.activeCount - 1
	p00 := matrix.values[p0*matrix.stride+p0]
	if err := checkTropicalMinPlusScalarPivot(matrix.nodes[p0], p00); err != nil {
		return err
	}

	eliminateSemiringScalarPivotInPlace(matrix, semiring.TropicalMinPlus{}, isTropicalZero)
	return nil
}

func isTropicalZero(v float64) bool {
	return math.IsInf(v, 1)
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

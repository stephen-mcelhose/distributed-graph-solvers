package reducer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

type eliminationOutcome struct {
	matrix workingMatrix[float64]
	passes int
}

// subdomainJob encapsulates one isolated internal subdomain Y_i and its couplings
// (B_i, C_i, D_i) to Capturing States X.
type subdomainJob struct {
	subdomainID     graph.SubdomainID
	capturingStates graph.CapturingStates
	internalNodes   []graph.NodeID
	workingMatrix   workingMatrix[float64]
}

// subdomainUpdate carries the local Schur update V_i = B_i * D_i^-1 * C_i on X x X.
type subdomainUpdate struct {
	subdomainID graph.SubdomainID
	deltas      [][]float64
	passes      int
}

// frobeniusNorm computes ||M||_F using two-pass maxAbs rescaling to prevent float64
// overflow on large matrices (e.g., 1e200) and underflow on tiny ones (e.g., 1e-200).
// For background on safe norm scaling (single-pass three-band variant), see
// Anderson, E. (2017), Algorithm 978, ACM TOMS 44(1), https://doi.org/10.1145/3061665.
func frobeniusNorm(m workingMatrix[float64]) float64 {
	var maxAbs float64
	for row := range m.activeCount {
		rowSlice := m.values[row*m.stride : row*m.stride+m.activeCount]
		for _, val := range rowSlice {
			if absVal := math.Abs(val); absVal > maxAbs {
				maxAbs = absVal
			} else if val != val {
				return math.NaN()
			}
		}
	}
	if maxAbs == 0.0 || math.IsInf(maxAbs, 1) {
		return maxAbs
	}
	var scaledSumSq float64
	for row := range m.activeCount {
		rowSlice := m.values[row*m.stride : row*m.stride+m.activeCount]
		for _, val := range rowSlice {
			scaled := val / maxAbs
			scaledSumSq += scaled * scaled
		}
	}
	return maxAbs * math.Sqrt(scaledSumSq)
}

type partitionedNodes struct {
	capturingStates graph.CapturingStates
	internalNodes   []graph.NodeID
}

func partitionIntoCapturingAndInternalNodes(
	systemGraph graph.SystemGraph,
) (partitionedNodes, error) {
	if len(systemGraph.CapturingStates) == 0 {
		return partitionedNodes{}, errors.New("capturing states cannot be empty")
	}

	capturingSet := make(map[graph.NodeID]struct{}, len(systemGraph.CapturingStates))
	orderedCapturing := make(graph.CapturingStates, len(systemGraph.CapturingStates))
	for i, nodeID := range systemGraph.CapturingStates {
		if _, exists := capturingSet[nodeID]; exists {
			return partitionedNodes{}, fmt.Errorf("duplicate capturing state %d", nodeID)
		}
		capturingSet[nodeID] = struct{}{}
		orderedCapturing[i] = nodeID
	}

	internalSet := make(map[graph.NodeID]struct{})
	for _, edge := range systemGraph.Edges {
		if edgeCarriesNoCoupling(edge, systemGraph.OperatorFamily) {
			continue
		}
		if _, isCap := capturingSet[edge.SourceNode]; !isCap {
			internalSet[edge.SourceNode] = struct{}{}
		}
		if _, isCap := capturingSet[edge.TargetNode]; !isCap {
			internalSet[edge.TargetNode] = struct{}{}
		}
	}

	internalNodes := make([]graph.NodeID, 0, len(internalSet))
	for nodeID := range internalSet {
		internalNodes = append(internalNodes, nodeID)
	}
	slices.Sort(internalNodes)

	return partitionedNodes{
		capturingStates: orderedCapturing,
		internalNodes:   internalNodes,
	}, nil
}

func indexSystemGraphByNodeID(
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

	values := make([]float64, totalNodes*totalNodes)
	for _, edge := range systemGraph.Edges {
		if edge.Weight == 0.0 {
			continue
		}
		rowIdx := indexByNode[edge.SourceNode]
		colIdx := indexByNode[edge.TargetNode]
		values[rowIdx*totalNodes+colIdx] += edge.Weight
	}
	return workingMatrix[float64]{
		nodes:       allNodes,
		stride:      totalNodes,
		activeCount: totalNodes,
		values:      values,
	}
}

func validateEdgesForFamily(edges []graph.Edge, family graph.OperatorFamily) error {
	for _, edge := range edges {
		if family == graph.OperatorFamilyTropicalMinPlus {
			// In TropicalMinPlus, +Inf is Zero() (absent edge); reject NaN and -Inf.
			if !(edge.Weight > math.Inf(-1)) {
				return fmt.Errorf(
					"edge (%d -> %d) has invalid weight %v for %q",
					edge.SourceNode, edge.TargetNode, edge.Weight, family,
				)
			}
			continue
		}
		if !(edge.Weight-edge.Weight == 0.0) {
			return fmt.Errorf(
				"edge (%d -> %d) has non-finite weight %v",
				edge.SourceNode, edge.TargetNode, edge.Weight,
			)
		}
	}
	return nil
}

// shiftToFundamentalForm converts a transition/path matrix M into Fundamental Form (I - M)
// in-place so standard linear Schur elimination computes the fundamental inverse (I - D)^-1.
func shiftToFundamentalForm(matrix workingMatrix[float64]) workingMatrix[float64] {
	for i, val := range matrix.values {
		matrix.values[i] = -val
	}
	for i := range matrix.activeCount {
		matrix.values[i*matrix.stride+i] += 1.0
	}
	return matrix
}

// recoverFromFundamentalForm transforms a reduced boundary operator S_L back from
// Fundamental Form via I - S_L to recover boundary transition or path weights.
func recoverFromFundamentalForm(boundaryValues [][]float64) [][]float64 {
	size := len(boundaryValues)
	recovered := make([][]float64, size)
	for i := range size {
		recovered[i] = make([]float64, size)
		for j := range size {
			if i == j {
				recovered[i][j] = 1.0 - boundaryValues[i][j]
			} else {
				recovered[i][j] = -boundaryValues[i][j]
			}
		}
	}
	return recovered
}

func eliminateInternalNodes(
	ctx context.Context,
	matrix workingMatrix[float64],
	internalNodes []graph.NodeID,
	policy ConditioningPolicy,
) (eliminationOutcome, error) {
	remaining := len(internalNodes)
	current := matrix
	passes := 0

	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return eliminationOutcome{}, err
		}
		passes++

		if remaining >= 2 {
			if err := eliminatePivotPairInPlace(&current, policy); err != nil {
				return eliminationOutcome{}, err
			}
			remaining -= 2
		} else {
			if err := eliminateScalarPivotInPlace(&current, policy); err != nil {
				return eliminationOutcome{}, err
			}
			remaining--
		}
	}

	return eliminationOutcome{matrix: current, passes: passes}, nil
}

func eliminatePivotPairInPlace(
	matrix *workingMatrix[float64],
	policy ConditioningPolicy,
) error {
	p0 := matrix.activeCount - 2
	p1 := matrix.activeCount - 1
	stride := matrix.stride
	vals := matrix.values

	p00 := vals[p0*stride+p0]
	p01 := vals[p0*stride+p1]
	p10 := vals[p1*stride+p0]
	p11 := vals[p1*stride+p1]

	inv, err := evaluatePivotPairConditioning(p00, p01, p10, p11, policy)
	if err != nil {
		return fmt.Errorf("pivot pair (%d, %d): %w", matrix.nodes[p0], matrix.nodes[p1], err)
	}

	nextActive := p0
	rowP0 := vals[p0*stride : p0*stride+nextActive]
	rowP1 := vals[p1*stride : p1*stride+nextActive]

	for row := range nextActive {
		rowOffset := row * stride
		b0 := vals[rowOffset+p0]
		b1 := vals[rowOffset+p1]
		if b0 == 0.0 && b1 == 0.0 {
			continue
		}
		scale0 := b0*inv[0] + b1*inv[2]
		scale1 := b0*inv[1] + b1*inv[3]
		destRow := vals[rowOffset : rowOffset+nextActive]
		for col := range nextActive {
			destRow[col] -= scale0*rowP0[col] + scale1*rowP1[col]
		}
	}

	matrix.activeCount = nextActive
	return nil
}

func eliminateScalarPivotInPlace(
	matrix *workingMatrix[float64],
	policy ConditioningPolicy,
) error {
	p0 := matrix.activeCount - 1
	stride := matrix.stride
	vals := matrix.values

	p00 := vals[p0*stride+p0]
	norm := frobeniusNorm(*matrix)
	relativePivot := math.Abs(p00) / norm
	// Per Go's IEEE-754 comparison rules (https://go.dev/ref/spec#Comparison_operators),
	// !(relativePivot >= ratio) rejects zero pivots, ill-conditioned pivots, NaN, and Inf overflow.
	if !(relativePivot >= policy.MinScalarPivotRelativeRatio) {
		return fmt.Errorf(
			"ill-conditioned 1x1 scalar pivot %d: |p00|=%e, ||M||_F=%e",
			matrix.nodes[p0], math.Abs(p00), norm,
		)
	}
	inv00 := 1.0 / p00
	if !(inv00-inv00 == 0.0) {
		return fmt.Errorf(
			"1x1 scalar pivot %d inversion overflowed: p00=%e, inv00=%e",
			matrix.nodes[p0], p00, inv00,
		)
	}

	rowP0 := vals[p0*stride : p0*stride+p0]
	for row := range p0 {
		rowOffset := row * stride
		b0 := vals[rowOffset+p0]
		if b0 == 0.0 {
			continue
		}
		scale := b0 * inv00
		destRow := vals[rowOffset : rowOffset+p0]
		for col := range p0 {
			destRow[col] -= scale * rowP0[col]
		}
	}

	matrix.activeCount = p0
	return nil
}

func evaluatePivotPairConditioning(
	pivot00 float64,
	pivot01 float64,
	pivot10 float64,
	pivot11 float64,
	policy ConditioningPolicy,
) ([4]float64, error) {
	maxAbs := max(
		math.Abs(pivot00),
		math.Abs(pivot01),
		math.Abs(pivot10),
		math.Abs(pivot11),
	)

	// Rescale by maxAbs before squaring and inverting to avoid float64 overflow/underflow.
	s00, s01 := pivot00/maxAbs, pivot01/maxAbs
	s10, s11 := pivot10/maxAbs, pivot11/maxAbs
	scaledDet := s00*s11 - s01*s10
	scaledFrobSq := s00*s00 + s01*s01 + s10*s10 + s11*s11
	kappaF := scaledFrobSq / math.Abs(scaledDet)

	// Per Go's IEEE-754 comparison rules (https://go.dev/ref/spec#Comparison_operators),
	// ordering comparisons with NaN always return false, so !(kappaF <= max) simultaneously
	// rejects ill-conditioned pivots (> max), singular blocks (+Inf), and NaN/Inf overflow.
	if !(kappaF <= policy.MaxFrobeniusConditionNumber) {
		return [4]float64{}, fmt.Errorf(
			"ill-conditioned 2x2 pivot block: kappa_F=%e > %e",
			kappaF, policy.MaxFrobeniusConditionNumber,
		)
	}

	inv := [4]float64{
		(s11 / scaledDet) / maxAbs,
		(-s01 / scaledDet) / maxAbs,
		(-s10 / scaledDet) / maxAbs,
		(s00 / scaledDet) / maxAbs,
	}
	for _, entry := range inv {
		if !(entry-entry == 0.0) {
			return [4]float64{}, fmt.Errorf(
				"2x2 pivot block inversion overflowed to non-finite value %e (maxAbs=%e)",
				entry, maxAbs,
			)
		}
	}
	return inv, nil
}

func edgeCarriesNoCoupling(edge graph.Edge, family graph.OperatorFamily) bool {
	switch family {
	case graph.OperatorFamilyEquilibrium,
		graph.OperatorFamilyMarkovTransition,
		graph.OperatorFamilyAcyclicPath:
		return edge.Weight == 0.0
	case graph.OperatorFamilyTropicalMinPlus:
		return math.IsInf(edge.Weight, 1)
	default:
		return edge.Weight == 0.0
	}
}

func auditSubdomainBoundaries(systemGraph graph.SystemGraph) ([]graph.BackdoorEdge, error) {
	partition, err := partitionIntoCapturingAndInternalNodes(systemGraph)
	if err != nil {
		return nil, err
	}

	capturingSet := make(map[graph.NodeID]struct{}, len(partition.capturingStates))
	for _, nodeID := range partition.capturingStates {
		capturingSet[nodeID] = struct{}{}
	}

	for _, internalNode := range partition.internalNodes {
		if _, ok := systemGraph.Subdomains[internalNode]; !ok {
			return nil, fmt.Errorf("internal node %d has no assigned subdomain", internalNode)
		}
	}

	var backdoors []graph.BackdoorEdge
	for _, edge := range systemGraph.Edges {
		if edgeCarriesNoCoupling(edge, systemGraph.OperatorFamily) {
			continue
		}
		_, srcIsCap := capturingSet[edge.SourceNode]
		_, dstIsCap := capturingSet[edge.TargetNode]
		if srcIsCap || dstIsCap {
			continue
		}
		srcSub := systemGraph.Subdomains[edge.SourceNode]
		dstSub := systemGraph.Subdomains[edge.TargetNode]
		if srcSub != dstSub {
			backdoors = append(backdoors, graph.BackdoorEdge{
				Edge:            edge,
				SourceSubdomain: srcSub,
				TargetSubdomain: dstSub,
			})
		}
	}
	return backdoors, nil
}

func splitIntoIndependentSubdomains(
	systemGraph graph.SystemGraph,
	useFundamentalForm bool,
) ([]subdomainJob, error) {
	partition, err := partitionIntoCapturingAndInternalNodes(systemGraph)
	if err != nil {
		return nil, err
	}

	capturingSet := nodeSetFromSlice(partition.capturingStates)
	nodesBySubdomain := groupNodesBySubdomain(partition.internalNodes, systemGraph.Subdomains)

	subIDs := make([]graph.SubdomainID, 0, len(nodesBySubdomain))
	for subID := range nodesBySubdomain {
		subIDs = append(subIDs, subID)
	}
	slices.SortFunc(subIDs, cmp.Compare)

	jobs := make([]subdomainJob, 0, len(subIDs))
	for _, subID := range subIDs {
		jobs = append(jobs, buildSubdomainJob(
			subID,
			partition.capturingStates,
			capturingSet,
			nodesBySubdomain[subID],
			systemGraph.Edges,
			useFundamentalForm,
		))
	}
	return jobs, nil
}

func nodeSetFromSlice(nodes []graph.NodeID) map[graph.NodeID]struct{} {
	set := make(map[graph.NodeID]struct{}, len(nodes))
	for _, nodeID := range nodes {
		set[nodeID] = struct{}{}
	}
	return set
}

func groupNodesBySubdomain(
	internalNodes []graph.NodeID,
	subdomains map[graph.NodeID]graph.SubdomainID,
) map[graph.SubdomainID][]graph.NodeID {
	grouped := make(map[graph.SubdomainID][]graph.NodeID)
	for _, internalNode := range internalNodes {
		subID := subdomains[internalNode]
		grouped[subID] = append(grouped[subID], internalNode)
	}
	return grouped
}

func buildSubdomainJob(
	subID graph.SubdomainID,
	capturingStates graph.CapturingStates,
	capturingSet map[graph.NodeID]struct{},
	subNodes []graph.NodeID,
	edges []graph.Edge,
	useFundamentalForm bool,
) subdomainJob {
	subNodeSet := nodeSetFromSlice(subNodes)
	totalNodes := len(capturingStates) + len(subNodes)
	jobNodes := make([]graph.NodeID, 0, totalNodes)
	jobNodes = append(jobNodes, capturingStates...)
	jobNodes = append(jobNodes, subNodes...)

	indexByNode := make(map[graph.NodeID]int, totalNodes)
	for i, nodeID := range jobNodes {
		indexByNode[nodeID] = i
	}

	values := make([]float64, totalNodes*totalNodes)
	for _, edge := range edges {
		if !edgeBelongsToSubdomainJob(edge, capturingSet, subNodeSet) {
			continue
		}
		weight := edge.Weight
		if useFundamentalForm {
			weight = -weight
		}
		rowIdx := indexByNode[edge.SourceNode]
		colIdx := indexByNode[edge.TargetNode]
		values[rowIdx*totalNodes+colIdx] += weight
	}

	if useFundamentalForm {
		capCount := len(capturingStates)
		for i := range len(subNodes) {
			diagIdx := capCount + i
			values[diagIdx*totalNodes+diagIdx] += 1.0
		}
	}

	return subdomainJob{
		subdomainID:     subID,
		capturingStates: capturingStates,
		internalNodes:   subNodes,
		workingMatrix: workingMatrix[float64]{
			nodes:       jobNodes,
			stride:      totalNodes,
			activeCount: totalNodes,
			values:      values,
		},
	}
}

func edgeBelongsToSubdomainJob(
	edge graph.Edge,
	capturingSet map[graph.NodeID]struct{},
	subNodeSet map[graph.NodeID]struct{},
) bool {
	if edge.Weight == 0.0 {
		return false
	}
	_, srcCap := capturingSet[edge.SourceNode]
	_, dstCap := capturingSet[edge.TargetNode]
	if srcCap && dstCap {
		return false
	}
	_, srcInSub := subNodeSet[edge.SourceNode]
	_, dstInSub := subNodeSet[edge.TargetNode]
	return (srcInSub || srcCap) && (dstInSub || dstCap)
}

func scatterSubdomainEliminations(
	ctx context.Context,
	jobs []subdomainJob,
	policy ConditioningPolicy,
) ([]subdomainUpdate, error) {
	updates := make([]subdomainUpdate, len(jobs))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(max(1, runtime.GOMAXPROCS(0)))

	for i, job := range jobs {
		group.Go(func() error {
			outcome, err := eliminateInternalNodes(
				groupCtx,
				job.workingMatrix,
				job.internalNodes,
				policy,
			)
			if err != nil {
				return fmt.Errorf("subdomain %q: %w", job.subdomainID, err)
			}
			// Because A_job was 0, reduced boundary is -V_i; negate to obtain V_i.
			negated := projectOntoCapturingStates(outcome.matrix, job.capturingStates)
			for r := range negated {
				for c := range negated[r] {
					negated[r][c] = -negated[r][c]
				}
			}
			updates[i] = subdomainUpdate{
				subdomainID: job.subdomainID,
				deltas:      negated,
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

func gatherSubdomainUpdates(
	systemGraph graph.SystemGraph,
	updates []subdomainUpdate,
	useFundamentalForm bool,
) graph.BoundaryOperator {
	values := initializeBoundaryBlock(systemGraph, useFundamentalForm)
	totalPasses := subtractSubdomainDeltas(values, updates)

	return graph.BoundaryOperator{
		DatasetID:         systemGraph.DatasetID,
		OperatorFamily:    systemGraph.OperatorFamily,
		CapturingStates:   slices.Clone(systemGraph.CapturingStates),
		Values:            values,
		EliminationPasses: totalPasses,
	}
}

func initializeBoundaryBlock(
	systemGraph graph.SystemGraph,
	useFundamentalForm bool,
) [][]float64 {
	capStates := systemGraph.CapturingStates
	size := len(capStates)
	idxByNode := make(map[graph.NodeID]int, size)
	for i, nodeID := range capStates {
		idxByNode[nodeID] = i
	}

	values := make([][]float64, size)
	for i := range size {
		values[i] = make([]float64, size)
		if useFundamentalForm {
			values[i][i] = 1.0
		}
	}

	sign := 1.0
	if useFundamentalForm {
		sign = -1.0
	}
	for _, edge := range systemGraph.Edges {
		r, rOk := idxByNode[edge.SourceNode]
		c, cOk := idxByNode[edge.TargetNode]
		if !rOk || !cOk {
			continue
		}
		values[r][c] += sign * edge.Weight
	}
	return values
}

func subtractSubdomainDeltas(values [][]float64, updates []subdomainUpdate) int {
	size := len(values)
	totalPasses := 0
	for _, update := range updates {
		totalPasses += update.passes
		for r := range size {
			for c := range size {
				values[r][c] -= update.deltas[r][c]
			}
		}
	}
	return totalPasses
}

func normalizeNonZeroBoundaryRows(operator graph.BoundaryOperator) (graph.BoundaryOperator, error) {
	size := len(operator.Values)
	normalized := make([][]float64, size)
	for i := range size {
		normalized[i] = make([]float64, len(operator.Values[i]))
		var rowSum float64
		for _, val := range operator.Values[i] {
			rowSum += val
		}
		if rowSum == 0.0 {
			continue
		}
		for j, val := range operator.Values[i] {
			normalized[i][j] = val / rowSum
		}
	}
	return graph.BoundaryOperator{
		DatasetID:         operator.DatasetID,
		OperatorFamily:    operator.OperatorFamily,
		CapturingStates:   slices.Clone(operator.CapturingStates),
		Values:            normalized,
		EliminationPasses: operator.EliminationPasses,
	}, nil
}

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

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/internal/graph"
)

// nodeKeyedWorkingMatrix is the internal coordinate-indexed sparse representation
// keyed directly by domain NodeIDs (never compacted 0..K-1 offsets).
type nodeKeyedWorkingMatrix struct {
	nodes  []graph.NodeID
	values map[graph.NodeID]map[graph.NodeID]float64
}

type eliminationOutcome struct {
	matrix nodeKeyedWorkingMatrix
	passes int
}

// subdomainJob encapsulates one isolated internal subdomain Y_i and its couplings
// (B_i, C_i, D_i) to Capturing States X.
type subdomainJob struct {
	subdomainID     graph.SubdomainID
	capturingStates graph.CapturingStates
	internalNodes   []graph.NodeID
	workingMatrix   nodeKeyedWorkingMatrix
}

// subdomainUpdate carries the local Schur update V_i = B_i * D_i^-1 * C_i on X x X.
type subdomainUpdate struct {
	subdomainID graph.SubdomainID
	deltas      [][]float64
	passes      int
}

func (m nodeKeyedWorkingMatrix) get(row, col graph.NodeID) float64 {
	rowMap := m.values[row]
	if rowMap == nil {
		return 0.0
	}
	return rowMap[col]
}

func (m nodeKeyedWorkingMatrix) set(row, col graph.NodeID, value float64) {
	if value == 0.0 {
		if rowMap := m.values[row]; rowMap != nil {
			delete(rowMap, col)
		}
		return
	}
	rowMap := m.values[row]
	if rowMap == nil {
		rowMap = make(map[graph.NodeID]float64)
		m.values[row] = rowMap
	}
	rowMap[col] = value
}

func (m nodeKeyedWorkingMatrix) frobeniusNorm() float64 {
	var sumSq float64
	for _, rowMap := range m.values {
		for _, val := range rowMap {
			sumSq += val * val
		}
	}
	return math.Sqrt(sumSq)
}

func partitionIntoCapturingAndInternalNodes(
	systemGraph graph.SystemGraph,
) (graph.PartitionedNodes, error) {
	if len(systemGraph.CapturingStates) == 0 {
		return graph.PartitionedNodes{}, errors.New("capturing states cannot be empty")
	}

	capturingSet := make(map[graph.NodeID]struct{}, len(systemGraph.CapturingStates))
	orderedCapturing := make(graph.CapturingStates, len(systemGraph.CapturingStates))
	for i, nodeID := range systemGraph.CapturingStates {
		if _, exists := capturingSet[nodeID]; exists {
			return graph.PartitionedNodes{}, fmt.Errorf("duplicate capturing state %d", nodeID)
		}
		capturingSet[nodeID] = struct{}{}
		orderedCapturing[i] = nodeID
	}

	internalSet := make(map[graph.NodeID]struct{})
	for _, edge := range systemGraph.Edges {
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

	return graph.PartitionedNodes{
		CapturingStates: orderedCapturing,
		InternalNodes:   internalNodes,
	}, nil
}

func indexSystemGraphByNodeID(
	systemGraph graph.SystemGraph,
	partition graph.PartitionedNodes,
) nodeKeyedWorkingMatrix {
	allNodes := make([]graph.NodeID, 0, len(partition.CapturingStates)+len(partition.InternalNodes))
	allNodes = append(allNodes, partition.CapturingStates...)
	allNodes = append(allNodes, partition.InternalNodes...)

	matrix := nodeKeyedWorkingMatrix{
		nodes:  allNodes,
		values: make(map[graph.NodeID]map[graph.NodeID]float64, len(allNodes)),
	}
	for _, edge := range systemGraph.Edges {
		if edge.Weight == 0.0 {
			continue
		}
		matrix.set(edge.SourceNode, edge.TargetNode, matrix.get(edge.SourceNode, edge.TargetNode)+edge.Weight)
	}
	return matrix
}

func validateOperatorFamily(family graph.OperatorFamily) error {
	switch family {
	case graph.OperatorFamilyEquilibrium,
		graph.OperatorFamilyMarkovTransition,
		graph.OperatorFamilyAcyclicPath:
		return nil
	default:
		return fmt.Errorf("unsupported operator family %q", family)
	}
}

func validateFiniteEdges(edges []graph.Edge) error {
	for _, edge := range edges {
		if math.IsNaN(edge.Weight) || math.IsInf(edge.Weight, 0) {
			return fmt.Errorf(
				"edge (%d -> %d) has non-finite weight %v",
				edge.SourceNode, edge.TargetNode, edge.Weight,
			)
		}
	}
	return nil
}

func isMarkovOrDirectedAcyclicGraph(family graph.OperatorFamily) bool {
	return family == graph.OperatorFamilyMarkovTransition ||
		family == graph.OperatorFamilyAcyclicPath
}

// shiftToFundamentalForm converts a transition/path matrix M into Fundamental Form (I - M)
// so standard linear Schur elimination computes the fundamental inverse (I - D)^-1.
func shiftToFundamentalForm(matrix nodeKeyedWorkingMatrix) nodeKeyedWorkingMatrix {
	shifted := nodeKeyedWorkingMatrix{
		nodes:  slices.Clone(matrix.nodes),
		values: make(map[graph.NodeID]map[graph.NodeID]float64, len(matrix.nodes)),
	}
	for row, rowMap := range matrix.values {
		for col, val := range rowMap {
			shifted.set(row, col, -val)
		}
	}
	for _, nodeID := range matrix.nodes {
		shifted.set(nodeID, nodeID, shifted.get(nodeID, nodeID)+1.0)
	}
	return shifted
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
	matrix nodeKeyedWorkingMatrix,
	internalNodes []graph.NodeID,
	policy ConditioningPolicy,
) (eliminationOutcome, error) {
	queue := slices.Clone(internalNodes)
	current := matrix
	passes := 0

	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return eliminationOutcome{}, err
		}
		passes++

		if len(queue) >= 2 {
			secondPivot := queue[len(queue)-1]
			firstPivot := queue[len(queue)-2]
			queue = queue[:len(queue)-2]

			next, err := eliminatePivotPair(current, firstPivot, secondPivot, policy)
			if err != nil {
				return eliminationOutcome{}, err
			}
			current = next
		} else {
			pivot := queue[0]
			queue = nil

			next, err := eliminateScalarPivot(current, pivot, policy)
			if err != nil {
				return eliminationOutcome{}, err
			}
			current = next
		}
	}

	return eliminationOutcome{matrix: current, passes: passes}, nil
}

func eliminatePivotPair(
	matrix nodeKeyedWorkingMatrix,
	firstPivot graph.NodeID,
	secondPivot graph.NodeID,
	policy ConditioningPolicy,
) (nodeKeyedWorkingMatrix, error) {
	p00 := matrix.get(firstPivot, firstPivot)
	p01 := matrix.get(firstPivot, secondPivot)
	p10 := matrix.get(secondPivot, firstPivot)
	p11 := matrix.get(secondPivot, secondPivot)

	inv, err := evaluatePivotPairConditioning(p00, p01, p10, p11, policy)
	if err != nil {
		return nodeKeyedWorkingMatrix{}, fmt.Errorf(
			"pivot pair (%d, %d): %w", firstPivot, secondPivot, err,
		)
	}

	remaining := excludeNodes(matrix.nodes, firstPivot, secondPivot)
	next := copyRetainedSubmatrix(matrix, remaining, firstPivot, secondPivot)
	outFirst := extractOutboundRow(matrix, firstPivot, firstPivot, secondPivot)
	outSecond := extractOutboundRow(matrix, secondPivot, firstPivot, secondPivot)

	applyPivotPairSchurUpdates(matrix, next, remaining, firstPivot, secondPivot, inv, outFirst, outSecond)
	return next, nil
}

func excludeNodes(nodes []graph.NodeID, excludedA, excludedB graph.NodeID) []graph.NodeID {
	remaining := make([]graph.NodeID, 0, len(nodes))
	for _, nodeID := range nodes {
		if nodeID != excludedA && nodeID != excludedB {
			remaining = append(remaining, nodeID)
		}
	}
	return remaining
}

func copyRetainedSubmatrix(
	matrix nodeKeyedWorkingMatrix,
	remaining []graph.NodeID,
	excludedA, excludedB graph.NodeID,
) nodeKeyedWorkingMatrix {
	next := nodeKeyedWorkingMatrix{
		nodes:  remaining,
		values: make(map[graph.NodeID]map[graph.NodeID]float64, len(remaining)),
	}
	for _, row := range remaining {
		for col, val := range matrix.values[row] {
			if col != excludedA && col != excludedB {
				next.set(row, col, val)
			}
		}
	}
	return next
}

func extractOutboundRow(
	matrix nodeKeyedWorkingMatrix,
	pivotRow, excludedA, excludedB graph.NodeID,
) map[graph.NodeID]float64 {
	outbound := make(map[graph.NodeID]float64)
	for col, val := range matrix.values[pivotRow] {
		if col != excludedA && col != excludedB {
			outbound[col] = val
		}
	}
	return outbound
}

func applyPivotPairSchurUpdates(
	source nodeKeyedWorkingMatrix,
	dest nodeKeyedWorkingMatrix,
	remaining []graph.NodeID,
	firstPivot, secondPivot graph.NodeID,
	inv [4]float64,
	outFirst, outSecond map[graph.NodeID]float64,
) {
	for _, row := range remaining {
		b0 := source.get(row, firstPivot)
		b1 := source.get(row, secondPivot)
		if b0 == 0.0 && b1 == 0.0 {
			continue
		}
		subtractScaledRow(dest, row, b0*inv[0]+b1*inv[2], outFirst)
		subtractScaledRow(dest, row, b0*inv[1]+b1*inv[3], outSecond)
	}
}

func subtractScaledRow(
	dest nodeKeyedWorkingMatrix,
	row graph.NodeID,
	scale float64,
	outbound map[graph.NodeID]float64,
) {
	if scale == 0.0 {
		return
	}
	for col, val := range outbound {
		dest.set(row, col, dest.get(row, col)-scale*val)
	}
}

func eliminateScalarPivot(
	matrix nodeKeyedWorkingMatrix,
	pivotNode graph.NodeID,
	policy ConditioningPolicy,
) (nodeKeyedWorkingMatrix, error) {
	p00 := matrix.get(pivotNode, pivotNode)
	norm := matrix.frobeniusNorm()
	if p00 == 0.0 || (norm > 0.0 && math.Abs(p00) < policy.MinScalarPivotRelativeRatio*norm) {
		return nodeKeyedWorkingMatrix{}, fmt.Errorf(
			"ill-conditioned 1x1 scalar pivot %d: |p00|=%e, ||M||_F=%e",
			pivotNode, math.Abs(p00), norm,
		)
	}
	inv00 := 1.0 / p00

	remaining := make([]graph.NodeID, 0, len(matrix.nodes)-1)
	for _, nodeID := range matrix.nodes {
		if nodeID != pivotNode {
			remaining = append(remaining, nodeID)
		}
	}

	next := nodeKeyedWorkingMatrix{
		nodes:  remaining,
		values: make(map[graph.NodeID]map[graph.NodeID]float64, len(remaining)),
	}
	for _, row := range remaining {
		for col, val := range matrix.values[row] {
			if col != pivotNode {
				next.set(row, col, val)
			}
		}
	}

	outPivot := make(map[graph.NodeID]float64)
	for col, val := range matrix.values[pivotNode] {
		if col != pivotNode {
			outPivot[col] = val
		}
	}

	for _, row := range remaining {
		b0 := matrix.get(row, pivotNode)
		if b0 == 0.0 {
			continue
		}
		w0 := b0 * inv00
		for col, c0 := range outPivot {
			next.set(row, col, next.get(row, col)-w0*c0)
		}
	}

	return next, nil
}

func evaluatePivotPairConditioning(
	pivot00 float64,
	pivot01 float64,
	pivot10 float64,
	pivot11 float64,
	policy ConditioningPolicy,
) ([4]float64, error) {
	for _, val := range [4]float64{pivot00, pivot01, pivot10, pivot11} {
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return [4]float64{}, errors.New("ill-conditioned 2x2 pivot block contains non-finite value")
		}
	}

	maxAbs := max(
		math.Abs(pivot00),
		math.Abs(pivot01),
		math.Abs(pivot10),
		math.Abs(pivot11),
	)
	if maxAbs == 0.0 {
		return [4]float64{}, errors.New("ill-conditioned singular 2x2 pivot block (all zeros)")
	}

	// Rescale by maxAbs before squaring and inverting to avoid float64 overflow/underflow
	s00, s01 := pivot00/maxAbs, pivot01/maxAbs
	s10, s11 := pivot10/maxAbs, pivot11/maxAbs
	scaledDet := s00*s11 - s01*s10
	if scaledDet == 0.0 || math.IsNaN(scaledDet) || math.IsInf(scaledDet, 0) {
		return [4]float64{}, errors.New("ill-conditioned singular 2x2 pivot block (det = 0)")
	}

	scaledFrobSq := s00*s00 + s01*s01 + s10*s10 + s11*s11
	kappaF := scaledFrobSq / math.Abs(scaledDet)
	if math.IsNaN(kappaF) || math.IsInf(kappaF, 0) || kappaF > policy.MaxFrobeniusConditionNumber {
		return [4]float64{}, fmt.Errorf(
			"ill-conditioned 2x2 pivot block: kappa_F=%e > %e",
			kappaF, policy.MaxFrobeniusConditionNumber,
		)
	}

	return [4]float64{
		(s11 / scaledDet) / maxAbs,
		(-s01 / scaledDet) / maxAbs,
		(-s10 / scaledDet) / maxAbs,
		(s00 / scaledDet) / maxAbs,
	}, nil
}

func projectOntoCapturingStates(
	matrix nodeKeyedWorkingMatrix,
	capturingStates graph.CapturingStates,
) [][]float64 {
	size := len(capturingStates)
	projected := make([][]float64, size)
	for i, rowNode := range capturingStates {
		projected[i] = make([]float64, size)
		for j, colNode := range capturingStates {
			projected[i][j] = matrix.get(rowNode, colNode)
		}
	}
	return projected
}

func auditSubdomainBoundaries(systemGraph graph.SystemGraph) ([]graph.BackdoorEdge, error) {
	partition, err := partitionIntoCapturingAndInternalNodes(systemGraph)
	if err != nil {
		return nil, err
	}

	capturingSet := make(map[graph.NodeID]struct{}, len(partition.CapturingStates))
	for _, nodeID := range partition.CapturingStates {
		capturingSet[nodeID] = struct{}{}
	}

	for _, internalNode := range partition.InternalNodes {
		if _, ok := systemGraph.Subdomains[internalNode]; !ok {
			return nil, fmt.Errorf("internal node %d has no assigned subdomain", internalNode)
		}
	}

	var backdoors []graph.BackdoorEdge
	for _, edge := range systemGraph.Edges {
		if edge.Weight == 0.0 {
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

	capturingSet := nodeSetFromSlice(partition.CapturingStates)
	nodesBySubdomain := groupNodesBySubdomain(partition.InternalNodes, systemGraph.Subdomains)

	subIDs := make([]graph.SubdomainID, 0, len(nodesBySubdomain))
	for subID := range nodesBySubdomain {
		subIDs = append(subIDs, subID)
	}
	slices.SortFunc(subIDs, cmp.Compare)

	jobs := make([]subdomainJob, 0, len(subIDs))
	for _, subID := range subIDs {
		jobs = append(jobs, buildSubdomainJob(
			subID,
			partition.CapturingStates,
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
	jobNodes := make([]graph.NodeID, 0, len(capturingStates)+len(subNodes))
	jobNodes = append(jobNodes, capturingStates...)
	jobNodes = append(jobNodes, subNodes...)

	working := nodeKeyedWorkingMatrix{
		nodes:  jobNodes,
		values: make(map[graph.NodeID]map[graph.NodeID]float64, len(jobNodes)),
	}

	for _, edge := range edges {
		if !edgeBelongsToSubdomainJob(edge, capturingSet, subNodeSet) {
			continue
		}
		weight := edge.Weight
		if useFundamentalForm {
			weight = -weight
		}
		working.set(edge.SourceNode, edge.TargetNode, working.get(edge.SourceNode, edge.TargetNode)+weight)
	}

	if useFundamentalForm {
		for _, n := range subNodes {
			working.set(n, n, working.get(n, n)+1.0)
		}
	}

	return subdomainJob{
		subdomainID:     subID,
		capturingStates: capturingStates,
		internalNodes:   subNodes,
		workingMatrix:   working,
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

	for _, edge := range systemGraph.Edges {
		r, rOk := idxByNode[edge.SourceNode]
		c, cOk := idxByNode[edge.TargetNode]
		if !rOk || !cOk {
			continue
		}
		if useFundamentalForm {
			values[r][c] -= edge.Weight
		} else {
			values[r][c] += edge.Weight
		}
	}

	totalPasses := 0
	for _, update := range updates {
		totalPasses += update.passes
		for r := range size {
			for c := range size {
				values[r][c] -= update.deltas[r][c]
			}
		}
	}

	return graph.BoundaryOperator{
		DatasetID:       systemGraph.DatasetID,
		OperatorFamily:  systemGraph.OperatorFamily,
		CapturingStates: slices.Clone(capStates),
		Values:          values,
		EliminationPass: totalPasses,
	}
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
		DatasetID:       operator.DatasetID,
		OperatorFamily:  operator.OperatorFamily,
		CapturingStates: slices.Clone(operator.CapturingStates),
		Values:          normalized,
		EliminationPass: operator.EliminationPass,
	}, nil
}

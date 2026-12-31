package reducer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// SemiringEdge represents a directed edge weighted in an arbitrary comparable Semiring[T].
type SemiringEdge[T comparable] struct {
	SourceNode graph.NodeID
	TargetNode graph.NodeID
	Weight     T
}

// SemiringGraph carries a directed graph weighted over a Semiring[T],
// with designated CapturingStates and Subdomains for parallel reduction.
type SemiringGraph[T comparable] struct {
	CapturingStates graph.CapturingStates
	Edges           []SemiringEdge[T]
	Subdomains      map[graph.NodeID]graph.SubdomainID
}

// SemiringBackdoorEdge records a non-zero edge that crosses distinct subdomains
// without passing through CapturingStates.
type SemiringBackdoorEdge[T comparable] struct {
	Edge            SemiringEdge[T]
	SourceSubdomain graph.SubdomainID
	TargetSubdomain graph.SubdomainID
}

// SemiringBackdoorEdgesError is returned by ReduceSemiringAcrossSubdomains when one or
// more non-zero edges cross distinct subdomains without passing through CapturingStates.
type SemiringBackdoorEdgesError[T comparable] struct {
	Edges []SemiringBackdoorEdge[T]
}

// Error implements the error interface.
func (e *SemiringBackdoorEdgesError[T]) Error() string {
	return fmt.Sprintf(
		"subdomain boundary audit failed: found %d backdoor edges bypassing capturing states",
		len(e.Edges),
	)
}

// SemiringGuard provides optional domain-specific hazard checks executed
// on input edges at entry (CheckEdge) and before eliminating a 2x2 pivot pair
// (CheckPair) or 1x1 scalar pivot (CheckScalar).
type SemiringGuard[T any] struct {
	CheckEdge   func(src, dst graph.NodeID, weight T) error
	CheckPair   func(p0, p1 graph.NodeID, d00, d01, d10, d11 T) error
	CheckScalar func(p0 graph.NodeID, d00 T) error
}

// SemiringReductionResult holds the reduced M×M boundary operator aligned strictly
// to SemiringGraph.CapturingStates and the total elimination passes performed.
type SemiringReductionResult[T any] struct {
	CapturingStates   graph.CapturingStates
	Values            [][]T
	EliminationPasses int
}

type semiringSubdomainJob[T comparable] struct {
	subdomainID     graph.SubdomainID
	capturingStates graph.CapturingStates
	internalNodes   []graph.NodeID
	matrix          workingMatrix[T]
}

type semiringSubdomainUpdate[T any] struct {
	deltas [][]T
	passes int
}

// ReduceSemiringToCapturingStates eliminates all internal nodes of g in a single
// domain (requiring no Subdomains map) and returns the reduced M×M boundary
// operator aligned strictly to g.CapturingStates:
//
//	S = A ⊕ (B ⊗ D* ⊗ C)
//
// It fails fast if ctx is nil/canceled, rig is nil, or CapturingStates is invalid.
func ReduceSemiringToCapturingStates[T comparable](
	ctx context.Context,
	rig semiring.Semiring[T],
	g SemiringGraph[T],
	guard SemiringGuard[T],
) (SemiringReductionResult[T], error) {
	if ctx == nil {
		return SemiringReductionResult[T]{}, errors.New("context cannot be nil")
	}
	if err := ctx.Err(); err != nil {
		return SemiringReductionResult[T]{}, err
	}
	if rig == nil {
		return SemiringReductionResult[T]{}, errors.New("semiring cannot be nil")
	}

	zero := rig.Zero()
	isZero := func(v T) bool { return v == zero }
	guard = normalizeSemiringGuard(guard)
	if err := validateSemiringEdges(g.Edges, guard.CheckEdge); err != nil {
		return SemiringReductionResult[T]{}, err
	}

	partition, err := partitionSemiringGraph(g, zero)
	if err != nil {
		return SemiringReductionResult[T]{}, err
	}

	mat := indexSemiringGraph(rig, g, partition, zero)
	reduced, passes, err := eliminateSemiringInternalNodes(
		ctx, mat, len(partition.internalNodes), rig, isZero, guard,
	)
	if err != nil {
		return SemiringReductionResult[T]{}, err
	}

	return SemiringReductionResult[T]{
		CapturingStates:   slices.Clone(partition.capturingStates),
		Values:            projectOntoCapturingStates(reduced, partition.capturingStates),
		EliminationPasses: passes,
	}, nil
}

func indexSemiringGraph[T comparable](
	s semiring.Semiring[T],
	g SemiringGraph[T],
	partition partitionedNodes,
	zero T,
) workingMatrix[T] {
	totalNodes := len(partition.capturingStates) + len(partition.internalNodes)
	allNodes := make([]graph.NodeID, 0, totalNodes)
	allNodes = append(allNodes, partition.capturingStates...)
	allNodes = append(allNodes, partition.internalNodes...)

	indexByNode := make(map[graph.NodeID]int, totalNodes)
	for i, nodeID := range allNodes {
		indexByNode[nodeID] = i
	}

	mat := newWorkingMatrix(allNodes, zero)
	for _, edge := range g.Edges {
		if edge.Weight == zero {
			continue
		}
		mat.Accumulate(indexByNode[edge.SourceNode], indexByNode[edge.TargetNode], edge.Weight, s)
	}
	return mat
}

// ReduceSemiringAcrossSubdomains partitions internal nodes by Subdomains,
// eliminates each disjoint subdomain in parallel with zero inter-worker
// communication during scatter, and gathers updates onto CapturingStates:
//
//	S = A ⊕ V_1 ⊕ ... ⊕ V_K
//
// It fails fast if ctx is canceled, rig is nil, CapturingStates is invalid, any
// internal node lacks a subdomain assignment, or any non-zero edge crosses
// distinct subdomains without passing through CapturingStates.
func ReduceSemiringAcrossSubdomains[T comparable](
	ctx context.Context,
	rig semiring.Semiring[T],
	g SemiringGraph[T],
	guard SemiringGuard[T],
) (SemiringReductionResult[T], error) {
	if ctx == nil {
		return SemiringReductionResult[T]{}, errors.New("context cannot be nil")
	}
	if err := ctx.Err(); err != nil {
		return SemiringReductionResult[T]{}, err
	}
	if rig == nil {
		return SemiringReductionResult[T]{}, errors.New("semiring cannot be nil")
	}

	zero := rig.Zero()
	isZero := func(v T) bool { return v == zero }
	guard = normalizeSemiringGuard(guard)
	if err := validateSemiringEdges(g.Edges, guard.CheckEdge); err != nil {
		return SemiringReductionResult[T]{}, err
	}

	partition, err := partitionSemiringGraph(g, zero)
	if err != nil {
		return SemiringReductionResult[T]{}, err
	}

	capturingSet := nodeSetFromSlice(partition.capturingStates)
	if err := auditSemiringSubdomainBoundaries(g, partition.internalNodes, capturingSet, zero); err != nil {
		return SemiringReductionResult[T]{}, err
	}

	jobs := splitSemiringSubdomains(rig, g, partition, capturingSet, zero)
	updates, err := scatterSemiringEliminations(ctx, rig, jobs, isZero, guard)
	if err != nil {
		return SemiringReductionResult[T]{}, err
	}

	return gatherSemiringUpdates(rig, g, partition.capturingStates, updates, zero), nil
}

func normalizeSemiringGuard[T any](guard SemiringGuard[T]) SemiringGuard[T] {
	if guard.CheckEdge == nil {
		guard.CheckEdge = func(graph.NodeID, graph.NodeID, T) error { return nil }
	}
	if guard.CheckPair == nil {
		guard.CheckPair = func(graph.NodeID, graph.NodeID, T, T, T, T) error { return nil }
	}
	if guard.CheckScalar == nil {
		guard.CheckScalar = func(graph.NodeID, T) error { return nil }
	}
	return guard
}

func validateSemiringEdges[T comparable](
	edges []SemiringEdge[T],
	checkEdge func(src, dst graph.NodeID, weight T) error,
) error {
	for _, edge := range edges {
		if err := checkEdge(edge.SourceNode, edge.TargetNode, edge.Weight); err != nil {
			return err
		}
	}
	return nil
}

func partitionSemiringGraph[T comparable](g SemiringGraph[T], zero T) (partitionedNodes, error) {
	if len(g.CapturingStates) == 0 {
		return partitionedNodes{}, errors.New("capturing states cannot be empty")
	}

	capturingSet := make(map[graph.NodeID]struct{}, len(g.CapturingStates))
	orderedCapturing := make(graph.CapturingStates, len(g.CapturingStates))
	for i, nodeID := range g.CapturingStates {
		if _, exists := capturingSet[nodeID]; exists {
			return partitionedNodes{}, fmt.Errorf("duplicate capturing state %d", nodeID)
		}
		capturingSet[nodeID] = struct{}{}
		orderedCapturing[i] = nodeID
	}

	internalSet := make(map[graph.NodeID]struct{})
	for _, edge := range g.Edges {
		if edge.Weight == zero {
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

func auditSemiringSubdomainBoundaries[T comparable](
	g SemiringGraph[T],
	internalNodes []graph.NodeID,
	capturingSet map[graph.NodeID]struct{},
	zero T,
) error {
	for _, internalNode := range internalNodes {
		if _, ok := g.Subdomains[internalNode]; !ok {
			return fmt.Errorf("internal node %d has no assigned subdomain", internalNode)
		}
	}

	var backdoors []SemiringBackdoorEdge[T]
	for _, edge := range g.Edges {
		if edge.Weight == zero {
			continue
		}
		_, srcCap := capturingSet[edge.SourceNode]
		_, dstCap := capturingSet[edge.TargetNode]
		if srcCap || dstCap {
			continue
		}
		srcSub := g.Subdomains[edge.SourceNode]
		dstSub := g.Subdomains[edge.TargetNode]
		if srcSub != dstSub {
			backdoors = append(backdoors, SemiringBackdoorEdge[T]{
				Edge:            edge,
				SourceSubdomain: srcSub,
				TargetSubdomain: dstSub,
			})
		}
	}
	if len(backdoors) > 0 {
		return &SemiringBackdoorEdgesError[T]{Edges: backdoors}
	}
	return nil
}

func splitSemiringSubdomains[T comparable](
	s semiring.Semiring[T],
	g SemiringGraph[T],
	partition partitionedNodes,
	capturingSet map[graph.NodeID]struct{},
	zero T,
) []semiringSubdomainJob[T] {
	grouped := groupNodesBySubdomain(partition.internalNodes, g.Subdomains)
	subIDs := make([]graph.SubdomainID, 0, len(grouped))
	for subID := range grouped {
		subIDs = append(subIDs, subID)
	}
	slices.SortFunc(subIDs, cmp.Compare)

	jobs := make([]semiringSubdomainJob[T], 0, len(subIDs))
	for _, subID := range subIDs {
		subNodes := grouped[subID]
		slices.Sort(subNodes)
		jobs = append(jobs, buildSemiringSubdomainJob(
			subID, s, partition.capturingStates, capturingSet, subNodes, g.Edges, zero,
		))
	}
	return jobs
}

func buildSemiringSubdomainJob[T comparable](
	subID graph.SubdomainID,
	s semiring.Semiring[T],
	capturingStates graph.CapturingStates,
	capturingSet map[graph.NodeID]struct{},
	subNodes []graph.NodeID,
	edges []SemiringEdge[T],
	zero T,
) semiringSubdomainJob[T] {
	subNodeSet := nodeSetFromSlice(subNodes)
	totalNodes := len(capturingStates) + len(subNodes)
	jobNodes := make([]graph.NodeID, 0, totalNodes)
	jobNodes = append(jobNodes, capturingStates...)
	jobNodes = append(jobNodes, subNodes...)

	indexByNode := make(map[graph.NodeID]int, totalNodes)
	for i, nodeID := range jobNodes {
		indexByNode[nodeID] = i
	}

	mat := newWorkingMatrix(jobNodes, zero)
	for _, edge := range edges {
		if edgeBelongsToSemiringSubdomain(edge, capturingSet, subNodeSet, zero) {
			mat.Accumulate(indexByNode[edge.SourceNode], indexByNode[edge.TargetNode], edge.Weight, s)
		}
	}

	return semiringSubdomainJob[T]{
		subdomainID:     subID,
		capturingStates: capturingStates,
		internalNodes:   subNodes,
		matrix:          mat,
	}
}

func edgeBelongsToSemiringSubdomain[T comparable](
	edge SemiringEdge[T],
	capturingSet map[graph.NodeID]struct{},
	subNodeSet map[graph.NodeID]struct{},
	zero T,
) bool {
	if edge.Weight == zero {
		return false
	}
	_, srcCap := capturingSet[edge.SourceNode]
	_, dstCap := capturingSet[edge.TargetNode]
	if srcCap && dstCap {
		return false
	}
	_, srcSub := subNodeSet[edge.SourceNode]
	_, dstSub := subNodeSet[edge.TargetNode]
	return (srcSub || srcCap) && (dstSub || dstCap)
}

func scatterSemiringEliminations[T comparable](
	ctx context.Context,
	s semiring.Semiring[T],
	jobs []semiringSubdomainJob[T],
	isZero func(T) bool,
	guard SemiringGuard[T],
) ([]semiringSubdomainUpdate[T], error) {
	updates := make([]semiringSubdomainUpdate[T], len(jobs))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(max(1, runtime.GOMAXPROCS(0)))

	for idx, job := range jobs {
		group.Go(func() error {
			mat, passes, err := eliminateSemiringInternalNodes(
				groupCtx,
				job.matrix,
				len(job.internalNodes),
				s,
				isZero,
				guard,
			)
			if err != nil {
				return fmt.Errorf("subdomain %q: %w", job.subdomainID, err)
			}
			updates[idx] = semiringSubdomainUpdate[T]{
				deltas: projectOntoCapturingStates(mat, job.capturingStates),
				passes: passes,
			}
			return nil
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}
	return updates, nil
}

func eliminateSemiringInternalNodes[T any](
	ctx context.Context,
	mat workingMatrix[T],
	internalCount int,
	s semiring.Semiring[T],
	isZero func(T) bool,
	guard SemiringGuard[T],
) (workingMatrix[T], int, error) {
	remaining := internalCount
	passes := 0

	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return workingMatrix[T]{}, 0, err
		}
		if remaining >= 2 {
			p0, p1 := mat.activeCount-2, mat.activeCount-1
			if err := guard.CheckPair(
				mat.nodes[p0], mat.nodes[p1],
				mat.Get(p0, p0), mat.Get(p0, p1),
				mat.Get(p1, p0), mat.Get(p1, p1),
			); err != nil {
				return workingMatrix[T]{}, 0, err
			}
			eliminateSemiringPivotPairInPlace(&mat, s, isZero)
			remaining -= 2
		} else {
			p0 := mat.activeCount - 1
			if err := guard.CheckScalar(mat.nodes[p0], mat.Get(p0, p0)); err != nil {
				return workingMatrix[T]{}, 0, err
			}
			eliminateSemiringScalarPivotInPlace(&mat, s, isZero)
			remaining--
		}
		passes++
	}

	return mat, passes, nil
}

func gatherSemiringUpdates[T comparable](
	s semiring.Semiring[T],
	g SemiringGraph[T],
	capturingStates graph.CapturingStates,
	updates []semiringSubdomainUpdate[T],
	zero T,
) SemiringReductionResult[T] {
	values := initializeSemiringBoundaryBlock(s, capturingStates, g.Edges, zero)
	totalPasses := accumulateSemiringDeltas(s, values, updates)

	return SemiringReductionResult[T]{
		CapturingStates:   slices.Clone(capturingStates),
		Values:            values,
		EliminationPasses: totalPasses,
	}
}

func initializeSemiringBoundaryBlock[T comparable](
	s semiring.Semiring[T],
	capturingStates graph.CapturingStates,
	edges []SemiringEdge[T],
	zero T,
) [][]T {
	m := len(capturingStates)
	idxByNode := make(map[graph.NodeID]int, m)
	for i, nodeID := range capturingStates {
		idxByNode[nodeID] = i
	}

	values := make([][]T, m)
	for i := range m {
		values[i] = make([]T, m)
		for j := range m {
			values[i][j] = zero
		}
	}

	for _, edge := range edges {
		if edge.Weight == zero {
			continue
		}
		r, rOK := idxByNode[edge.SourceNode]
		c, cOK := idxByNode[edge.TargetNode]
		if rOK && cOK {
			values[r][c] = s.Plus(values[r][c], edge.Weight)
		}
	}
	return values
}

func accumulateSemiringDeltas[T any](
	s semiring.Semiring[T],
	values [][]T,
	updates []semiringSubdomainUpdate[T],
) int {
	m := len(values)
	totalPasses := 0
	for _, update := range updates {
		totalPasses += update.passes
		for r := range m {
			for c := range m {
				values[r][c] = s.Plus(values[r][c], update.deltas[r][c])
			}
		}
	}
	return totalPasses
}

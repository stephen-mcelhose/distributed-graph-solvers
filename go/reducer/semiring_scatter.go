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

// SemiringEdge represents a directed edge weighted in an arbitrary Semiring[T].
type SemiringEdge[T any] struct {
	SourceNode graph.NodeID
	TargetNode graph.NodeID
	Weight     T
}

// SemiringGraph carries a directed graph weighted over a Semiring[T],
// with designated CapturingStates and Subdomains for parallel reduction.
type SemiringGraph[T any] struct {
	CapturingStates graph.CapturingStates
	Edges           []SemiringEdge[T]
	Subdomains      map[graph.NodeID]graph.SubdomainID
}

// SemiringGuard provides optional domain-specific hazard checks executed
// before eliminating a 2x2 pivot pair or 1x1 scalar pivot.
type SemiringGuard[T any] struct {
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

type semiringSubdomainJob[T any] struct {
	subdomainID     graph.SubdomainID
	capturingStates graph.CapturingStates
	internalNodes   []graph.NodeID
	matrix          workingMatrix[T]
}

type semiringSubdomainUpdate[T any] struct {
	deltas [][]T
	passes int
}

// ReduceSemiringAcrossSubdomains partitions internal nodes by Subdomains,
// eliminates each disjoint subdomain in parallel with zero inter-worker
// communication during scatter, and gathers updates onto CapturingStates:
//
//	S = A ⊕ V_1 ⊕ ... ⊕ V_K
//
// It fails fast if CapturingStates is invalid, any internal node lacks a
// subdomain assignment, or any non-zero edge crosses distinct subdomains
// without passing through CapturingStates.
func ReduceSemiringAcrossSubdomains[T any](
	ctx context.Context,
	s semiring.Semiring[T],
	g SemiringGraph[T],
	isZero func(T) bool,
	guard SemiringGuard[T],
) (SemiringReductionResult[T], error) {
	if s == nil {
		return SemiringReductionResult[T]{}, errors.New("semiring cannot be nil")
	}
	if isZero == nil {
		return SemiringReductionResult[T]{}, errors.New("isZero predicate cannot be nil")
	}

	partition, err := partitionSemiringGraph(g)
	if err != nil {
		return SemiringReductionResult[T]{}, err
	}

	capturingSet := nodeSetFromSlice(partition.capturingStates)
	if err := auditSemiringBackdoors(g, partition.internalNodes, capturingSet, isZero); err != nil {
		return SemiringReductionResult[T]{}, err
	}

	jobs := splitSemiringSubdomains(s, g, partition, capturingSet, isZero)
	updates, err := scatterSemiringEliminations(ctx, s, jobs, isZero, guard)
	if err != nil {
		return SemiringReductionResult[T]{}, err
	}

	return gatherSemiringUpdates(s, g, partition.capturingStates, updates, isZero), nil
}

func partitionSemiringGraph[T any](g SemiringGraph[T]) (partitionedNodes, error) {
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

func auditSemiringBackdoors[T any](
	g SemiringGraph[T],
	internalNodes []graph.NodeID,
	capturingSet map[graph.NodeID]struct{},
	isZero func(T) bool,
) error {
	for _, internalNode := range internalNodes {
		if _, ok := g.Subdomains[internalNode]; !ok {
			return fmt.Errorf("internal node %d has no assigned subdomain", internalNode)
		}
	}

	var backdoors int
	for _, edge := range g.Edges {
		if isZero(edge.Weight) {
			continue
		}
		_, srcCap := capturingSet[edge.SourceNode]
		_, dstCap := capturingSet[edge.TargetNode]
		if srcCap || dstCap {
			continue
		}
		if g.Subdomains[edge.SourceNode] != g.Subdomains[edge.TargetNode] {
			backdoors++
		}
	}
	if backdoors > 0 {
		return fmt.Errorf("subdomain boundary audit failed: found %d backdoor edges bypassing capturing states", backdoors)
	}
	return nil
}

func splitSemiringSubdomains[T any](
	s semiring.Semiring[T],
	g SemiringGraph[T],
	partition partitionedNodes,
	capturingSet map[graph.NodeID]struct{},
	isZero func(T) bool,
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
		subNodeSet := nodeSetFromSlice(subNodes)

		totalNodes := len(partition.capturingStates) + len(subNodes)
		jobNodes := make([]graph.NodeID, 0, totalNodes)
		jobNodes = append(jobNodes, partition.capturingStates...)
		jobNodes = append(jobNodes, subNodes...)

		indexByNode := make(map[graph.NodeID]int, totalNodes)
		for i, nodeID := range jobNodes {
			indexByNode[nodeID] = i
		}

		mat := newWorkingMatrix(jobNodes, s.Zero())
		for _, edge := range g.Edges {
			if isZero(edge.Weight) {
				continue
			}
			_, srcCap := capturingSet[edge.SourceNode]
			_, dstCap := capturingSet[edge.TargetNode]
			if srcCap && dstCap {
				continue
			}
			_, srcSub := subNodeSet[edge.SourceNode]
			_, dstSub := subNodeSet[edge.TargetNode]
			if (srcSub || srcCap) && (dstSub || dstCap) {
				mat.Accumulate(indexByNode[edge.SourceNode], indexByNode[edge.TargetNode], edge.Weight, s)
			}
		}

		jobs = append(jobs, semiringSubdomainJob[T]{
			subdomainID:     subID,
			capturingStates: partition.capturingStates,
			internalNodes:   subNodes,
			matrix:          mat,
		})
	}
	return jobs
}

func scatterSemiringEliminations[T any](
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
			mat := job.matrix
			remaining := len(job.internalNodes)
			passes := 0

			for remaining > 0 {
				if err := groupCtx.Err(); err != nil {
					return err
				}
				if remaining >= 2 {
					if guard.CheckPair != nil {
						p0, p1 := mat.activeCount-2, mat.activeCount-1
						st := mat.stride
						if err := guard.CheckPair(
							mat.nodes[p0], mat.nodes[p1],
							mat.values[p0*st+p0], mat.values[p0*st+p1],
							mat.values[p1*st+p0], mat.values[p1*st+p1],
						); err != nil {
							return fmt.Errorf("subdomain %q: %w", job.subdomainID, err)
						}
					}
					eliminateSemiringPivotPairInPlace(&mat, s, isZero)
					remaining -= 2
				} else {
					if guard.CheckScalar != nil {
						p0 := mat.activeCount - 1
						if err := guard.CheckScalar(mat.nodes[p0], mat.values[p0*mat.stride+p0]); err != nil {
							return fmt.Errorf("subdomain %q: %w", job.subdomainID, err)
						}
					}
					eliminateSemiringScalarPivotInPlace(&mat, s, isZero)
					remaining--
				}
				passes++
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

func gatherSemiringUpdates[T any](
	s semiring.Semiring[T],
	g SemiringGraph[T],
	capturingStates graph.CapturingStates,
	updates []semiringSubdomainUpdate[T],
	isZero func(T) bool,
) SemiringReductionResult[T] {
	m := len(capturingStates)
	idxByNode := make(map[graph.NodeID]int, m)
	for i, nodeID := range capturingStates {
		idxByNode[nodeID] = i
	}

	zero := s.Zero()
	values := make([][]T, m)
	for i := range m {
		values[i] = make([]T, m)
		for j := range m {
			values[i][j] = zero
		}
	}

	for _, edge := range g.Edges {
		if isZero(edge.Weight) {
			continue
		}
		r, rOK := idxByNode[edge.SourceNode]
		c, cOK := idxByNode[edge.TargetNode]
		if rOK && cOK {
			values[r][c] = s.Plus(values[r][c], edge.Weight)
		}
	}

	totalPasses := 0
	for _, update := range updates {
		totalPasses += update.passes
		for r := range m {
			for c := range m {
				values[r][c] = s.Plus(values[r][c], update.deltas[r][c])
			}
		}
	}

	return SemiringReductionResult[T]{
		CapturingStates:   slices.Clone(capturingStates),
		Values:            values,
		EliminationPasses: totalPasses,
	}
}

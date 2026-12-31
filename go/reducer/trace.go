package reducer

import (
	"context"
	"errors"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// EliminationStep snapshots the active graph state at one step of traced reduction.
// Pass 0 records the initial compacted graph before any elimination (PivotNodes is nil);
// Pass k >= 1 records the state immediately after eliminating PivotNodes (a 2x2 pair or
// trailing 1x1 scalar pivot). ActiveNodes and Edges are defensively cloned snapshots.
type EliminationStep[T comparable] struct {
	Pass        int
	PivotNodes  []graph.NodeID
	ActiveNodes []graph.NodeID
	Edges       []SemiringEdge[T]
}

// ReduceSemiringWithTrace behaves identically to [ReduceSemiringToCapturingStates],
// while also returning the full sequence of [EliminationStep] snapshots from Pass 0
// (initial graph) through the final M×M boundary graph.
//
// This opt-in traced path leaves [ReduceSemiringToCapturingStates] completely free of
// snapshot overhead and is intended for interactive visualization, debugging, and audits.
func ReduceSemiringWithTrace[T comparable](
	ctx context.Context,
	rig semiring.Semiring[T],
	g SemiringGraph[T],
	guard SemiringGuard[T],
) (SemiringReductionResult[T], []EliminationStep[T], error) {
	if ctx == nil {
		return SemiringReductionResult[T]{}, nil, errors.New("context cannot be nil")
	}
	if err := ctx.Err(); err != nil {
		return SemiringReductionResult[T]{}, nil, err
	}
	if rig == nil {
		return SemiringReductionResult[T]{}, nil, errors.New("semiring cannot be nil")
	}

	zero := rig.Zero()
	isZero := func(v T) bool { return v == zero }
	guard = normalizeSemiringGuard(guard)
	if err := validateSemiringEdges(g.Edges, guard.CheckEdge); err != nil {
		return SemiringReductionResult[T]{}, nil, err
	}

	partition, err := partitionSemiringGraph(g, zero)
	if err != nil {
		return SemiringReductionResult[T]{}, nil, err
	}

	mat := indexSemiringGraph(rig, g, partition, zero)
	remaining := len(partition.internalNodes)
	expectedPasses := (remaining + 1) / 2
	steps := make([]EliminationStep[T], 0, expectedPasses+1)
	steps = append(steps, snapshotWorkingMatrix(0, nil, mat, isZero))

	passes := 0
	for remaining > 0 {
		if err := ctx.Err(); err != nil {
			return SemiringReductionResult[T]{}, nil, err
		}
		passes++

		if remaining >= 2 {
			p0 := mat.activeCount - 2
			p1 := mat.activeCount - 1
			p0ID, p1ID := mat.nodes[p0], mat.nodes[p1]
			if err := guard.CheckPair(
				p0ID, p1ID,
				mat.Get(p0, p0), mat.Get(p0, p1), mat.Get(p1, p0), mat.Get(p1, p1),
			); err != nil {
				return SemiringReductionResult[T]{}, nil, err
			}
			eliminateSemiringPivotPairInPlace(&mat, rig, isZero)
			remaining -= 2
			steps = append(steps, snapshotWorkingMatrix(passes, []graph.NodeID{p0ID, p1ID}, mat, isZero))
		} else {
			p0 := mat.activeCount - 1
			p0ID := mat.nodes[p0]
			if err := guard.CheckScalar(p0ID, mat.Get(p0, p0)); err != nil {
				return SemiringReductionResult[T]{}, nil, err
			}
			eliminateSemiringScalarPivotInPlace(&mat, rig, isZero)
			remaining--
			steps = append(steps, snapshotWorkingMatrix(passes, []graph.NodeID{p0ID}, mat, isZero))
		}
	}

	res := SemiringReductionResult[T]{
		CapturingStates:   slices.Clone(partition.capturingStates),
		Values:            projectOntoCapturingStates(mat, partition.capturingStates),
		EliminationPasses: passes,
	}
	return res, steps, nil
}

func snapshotWorkingMatrix[T comparable](
	pass int,
	pivots []graph.NodeID,
	mat workingMatrix[T],
	isZero func(T) bool,
) EliminationStep[T] {
	active := slices.Clone(mat.nodes[:mat.activeCount])
	var edges []SemiringEdge[T]
	for r := range mat.activeCount {
		src := mat.nodes[r]
		rowOffset := r * mat.stride
		for c := range mat.activeCount {
			w := mat.values[rowOffset+c]
			if isZero(w) {
				continue
			}
			edges = append(edges, SemiringEdge[T]{
				SourceNode: src,
				TargetNode: mat.nodes[c],
				Weight:     w,
			})
		}
	}
	return EliminationStep[T]{
		Pass:        pass,
		PivotNodes:  pivots,
		ActiveNodes: active,
		Edges:       edges,
	}
}

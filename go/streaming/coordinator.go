package streaming

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// BoundaryCoordinator maintains the live M x M reduced boundary operator
// S = A ⊕ ⨁_k V_k from SubdomainDelta[T] messages delivered by any driver.
type BoundaryCoordinator[T comparable] struct {
	mu              sync.RWMutex
	rig             semiring.Semiring[T]
	capturingStates graph.CapturingStates
	capIndex        map[graph.NodeID]int

	baseBoundary       [][]T // direct X <-> X boundary edges A
	liveBoundary       [][]T // live reduced boundary S = A ⊕ ⨁_k V_k
	lastSeqBySubdomain map[graph.SubdomainID]uint64
	lastContribBySub   map[graph.SubdomainID][][]T
}

// NewBoundaryCoordinator validates arguments once at the public boundary and
// constructs a pure, transport-agnostic BoundaryCoordinator[T].
func NewBoundaryCoordinator[T comparable](
	rig semiring.Semiring[T],
	capturingStates graph.CapturingStates,
) (*BoundaryCoordinator[T], error) {
	if rig == nil {
		return nil, fmt.Errorf("%w: rig must not be nil", ErrInvalidArgument)
	}
	if len(capturingStates) == 0 {
		return nil, fmt.Errorf("%w: capturingStates must be non-empty", ErrInvalidArgument)
	}
	capIndex := make(map[graph.NodeID]int, len(capturingStates))
	for i, id := range capturingStates {
		if _, dup := capIndex[id]; dup {
			return nil, fmt.Errorf("%w: duplicate CapturingState %d", ErrInvalidArgument, id)
		}
		capIndex[id] = i
	}

	m := len(capturingStates)
	zero := rig.Zero()

	return &BoundaryCoordinator[T]{
		rig:                rig,
		capturingStates:    slices.Clone(capturingStates),
		capIndex:           capIndex,
		baseBoundary:       newZeroMatrix(m, zero),
		liveBoundary:       newZeroMatrix(m, zero),
		lastSeqBySubdomain: make(map[graph.SubdomainID]uint64),
		lastContribBySub:   make(map[graph.SubdomainID][][]T),
	}, nil
}

// UpdateBoundaryEdge updates a direct CapturingState -> CapturingState edge in A
// and refreshes the live boundary operator.
func (c *BoundaryCoordinator[T]) UpdateBoundaryEdge(update EdgeUpdate[T]) error {
	srcIdx, okSrc := c.capIndex[update.SourceNode]
	dstIdx, okDst := c.capIndex[update.TargetNode]
	if !okSrc || !okDst {
		return ErrNonBoundaryEdgeInCoordinator
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.baseBoundary[srcIdx][dstIdx] = update.Weight
	c.recomputeLiveBoundaryLocked()
	return nil
}

// ApplyDelta applies a single SubdomainDelta[T] with sequence-number idempotency
// (C-19). Stale or duplicate sequences (delta.Sequence <= lastSeq) are dropped
// cleanly and return (false, nil).
func (c *BoundaryCoordinator[T]) ApplyDelta(delta SubdomainDelta[T]) (bool, error) {
	if delta.SubdomainID == "" || delta.Sequence == 0 {
		return false, fmt.Errorf("%w: SubdomainID must be non-empty and Sequence > 0", ErrInvalidDelta)
	}
	m := len(c.capturingStates)
	if !hasSquareDimensions(delta.BoundaryContribution, m) {
		return false, fmt.Errorf("%w: BoundaryContribution must be %dx%d", ErrInvalidDelta, m, m)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if delta.Sequence <= c.lastSeqBySubdomain[delta.SubdomainID] {
		return false, nil
	}
	c.lastSeqBySubdomain[delta.SubdomainID] = delta.Sequence
	c.lastContribBySub[delta.SubdomainID] = cloneMatrix(delta.BoundaryContribution)
	c.recomputeLiveBoundaryLocked()
	return true, nil
}

// Snapshot returns a defensive deep copy of the current live M x M boundary operator.
func (c *BoundaryCoordinator[T]) Snapshot() reducer.SemiringReductionResult[T] {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return reducer.SemiringReductionResult[T]{
		CapturingStates: slices.Clone(c.capturingStates),
		Values:          cloneMatrix(c.liveBoundary),
	}
}

func (c *BoundaryCoordinator[T]) recomputeLiveBoundaryLocked() {
	m := len(c.capturingStates)
	next := cloneMatrix(c.baseBoundary)
	for _, subID := range slices.Sorted(maps.Keys(c.lastContribBySub)) {
		contrib := c.lastContribBySub[subID]
		for i := range m {
			for j := range m {
				next[i][j] = c.rig.Plus(next[i][j], contrib[i][j])
			}
		}
	}
	c.liveBoundary = next
}

func hasSquareDimensions[T comparable](mat [][]T, m int) bool {
	if len(mat) != m {
		return false
	}
	for i := range m {
		if len(mat[i]) != m {
			return false
		}
	}
	return true
}

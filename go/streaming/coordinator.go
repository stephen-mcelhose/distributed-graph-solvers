package streaming

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

const defaultResumInterval uint64 = 256

// BoundaryCoordinator maintains the live M x M reduced boundary operator from
// asynchronous SubdomainDelta[T] messages across all subdomains.
//
// When the configured Semiring[T] also implements semiring.SubtractiveSemiring[T]
// (detected once in NewBoundaryCoordinator), ApplyDelta updates the live boundary
// in O(M^2) using ContributionDelta and periodically re-sums A ⊕ ⨁_k V_k every
// ResumInterval updates to prevent floating-point cancellation drift (T-12).
// Non-subtractive semirings combine cached BoundaryContributions in O(K * M^2).
type BoundaryCoordinator[T comparable] struct {
	mu             sync.RWMutex
	semiring       semiring.Semiring[T]
	hasSubtractive bool
	validateWeight func(T) error

	capturingStates graph.CapturingStates
	capIndex        map[graph.NodeID]int
	resumInterval   uint64

	baseBoundary       [][]T // direct X <-> X boundary edges A
	liveBoundary       [][]T // live reduced boundary S = A ⊕ ⨁_k V_k
	lastSeqBySubdomain map[graph.SubdomainID]uint64
	lastContribBySub   map[graph.SubdomainID][][]T
	appliedCount       uint64
	resumCount         uint64
}

// NewBoundaryCoordinator validates configuration once at the public boundary and
// detects optional SubtractiveSemiring[T] capability.
func NewBoundaryCoordinator[T comparable](cfg CoordinatorConfig[T]) (*BoundaryCoordinator[T], error) {
	if cfg.Semiring == nil {
		return nil, fmt.Errorf("%w: Semiring must not be nil", ErrInvalidConfig)
	}
	if len(cfg.CapturingStates) == 0 {
		return nil, fmt.Errorf("%w: CapturingStates must be non-empty", ErrInvalidConfig)
	}
	capIndex := make(map[graph.NodeID]int, len(cfg.CapturingStates))
	for i, id := range cfg.CapturingStates {
		if _, dup := capIndex[id]; dup {
			return nil, fmt.Errorf("%w: duplicate CapturingState %d", ErrInvalidConfig, id)
		}
		capIndex[id] = i
	}
	resumInterval := cfg.ResumInterval
	if resumInterval == 0 {
		resumInterval = defaultResumInterval
	}

	_, hasSub := any(cfg.Semiring).(semiring.SubtractiveSemiring[T])
	m := len(cfg.CapturingStates)
	zero := cfg.Semiring.Zero()

	return &BoundaryCoordinator[T]{
		semiring:           cfg.Semiring,
		hasSubtractive:     hasSub,
		validateWeight:     cfg.ValidateWeight,
		capturingStates:    slices.Clone(cfg.CapturingStates),
		capIndex:           capIndex,
		resumInterval:      resumInterval,
		baseBoundary:       newZeroMatrix(m, zero),
		liveBoundary:       newZeroMatrix(m, zero),
		lastSeqBySubdomain: make(map[graph.SubdomainID]uint64),
		lastContribBySub:   make(map[graph.SubdomainID][][]T),
	}, nil
}

// UpdateBoundaryEdge updates a direct CapturingState -> CapturingState edge in A
// and refreshes the live boundary operator.
func (c *BoundaryCoordinator[T]) UpdateBoundaryEdge(update EdgeUpdate[T]) error {
	if c.validateWeight != nil {
		if err := c.validateWeight(update.Weight); err != nil {
			return err
		}
	}
	srcIdx, okSrc := c.capIndex[update.SourceNode]
	dstIdx, okDst := c.capIndex[update.TargetNode]
	if !okSrc || !okDst {
		return ErrNonBoundaryEdgeInCoordinator
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.baseBoundary[srcIdx][dstIdx] = update.Weight
	c.recomputeExactLiveBoundaryLocked()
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
	hasValidDelta := len(delta.ContributionDelta) > 0
	if hasValidDelta && !hasSquareDimensions(delta.ContributionDelta, m) {
		return false, fmt.Errorf("%w: ContributionDelta must be %dx%d", ErrInvalidDelta, m, m)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	prevSeq := c.lastSeqBySubdomain[delta.SubdomainID]
	if delta.Sequence <= prevSeq {
		return false, nil
	}

	// Only apply the O(M^2) incremental delta when sequences arrive consecutively
	// (delta.Sequence == prevSeq + 1) and the semiring supports subtraction.
	// If a sequence was skipped/reordered, fall back to exact re-sum from cached Full contributions.
	isConsecutive := delta.Sequence == prevSeq+1

	c.lastSeqBySubdomain[delta.SubdomainID] = delta.Sequence
	c.lastContribBySub[delta.SubdomainID] = cloneMatrix(delta.BoundaryContribution)
	c.appliedCount++

	if c.hasSubtractive && hasValidDelta && isConsecutive && c.appliedCount%c.resumInterval != 0 {
		for i := range m {
			for j := range m {
				c.liveBoundary[i][j] = c.semiring.Plus(c.liveBoundary[i][j], delta.ContributionDelta[i][j])
			}
		}
		return true, nil
	}

	c.recomputeExactLiveBoundaryLocked()
	return true, nil
}

// Run consumes live SubdomainDelta[T] messages from any DeltaSubscriber[T]
// (single-machine InMemoryTransport or remote network transport) until ctx is
// cancelled or the subscriber channel closes.
func (c *BoundaryCoordinator[T]) Run(ctx context.Context, sub DeltaSubscriber[T]) error {
	if ctx == nil || sub == nil {
		return fmt.Errorf("%w: context and DeltaSubscriber must not be nil", ErrInvalidConfig)
	}
	ch, err := sub.Subscribe(ctx)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case delta, ok := <-ch:
			if !ok {
				return nil
			}
			if _, err := c.ApplyDelta(delta); err != nil {
				return err
			}
		}
	}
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

// ResumCount returns how many full A ⊕ ⨁_k V_k re-anchors (T-12) have executed.
func (c *BoundaryCoordinator[T]) ResumCount() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.resumCount
}

func (c *BoundaryCoordinator[T]) recomputeExactLiveBoundaryLocked() {
	m := len(c.capturingStates)
	next := cloneMatrix(c.baseBoundary)
	for _, contrib := range c.lastContribBySub {
		for i := range m {
			for j := range m {
				next[i][j] = c.semiring.Plus(next[i][j], contrib[i][j])
			}
		}
	}
	c.liveBoundary = next
	c.resumCount++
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

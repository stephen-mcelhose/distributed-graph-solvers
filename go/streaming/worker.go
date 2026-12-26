package streaming

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// SubdomainWorker owns one isolated internal subdomain Y_k, re-eliminates only
// its local subgraph on live edge updates, and returns a compact M x M
// SubdomainDelta[T] for any local or network driver to forward.
type SubdomainWorker[T comparable] struct {
	mu              sync.Mutex
	subdomainID     graph.SubdomainID
	semiring        semiring.Semiring[T]
	guard           reducer.SemiringGuard[T]
	capturingStates graph.CapturingStates
	capturingSet    map[graph.NodeID]struct{}

	activeEdges map[directedEdgeKey]T
	sequence    uint64
}

// NewSubdomainWorker validates arguments once at the public boundary and
// constructs a pure, transport-agnostic SubdomainWorker[T].
func NewSubdomainWorker[T comparable](
	subdomainID graph.SubdomainID,
	s semiring.Semiring[T],
	guard reducer.SemiringGuard[T],
	capturingStates graph.CapturingStates,
) (*SubdomainWorker[T], error) {
	if subdomainID == "" {
		return nil, fmt.Errorf("%w: subdomainID must be non-empty", ErrInvalidArgument)
	}
	if s == nil {
		return nil, fmt.Errorf("%w: semiring must not be nil", ErrInvalidArgument)
	}
	if len(capturingStates) == 0 {
		return nil, fmt.Errorf("%w: capturingStates must be non-empty", ErrInvalidArgument)
	}
	capSet := make(map[graph.NodeID]struct{}, len(capturingStates))
	for _, id := range capturingStates {
		if _, dup := capSet[id]; dup {
			return nil, fmt.Errorf("%w: duplicate CapturingState %d", ErrInvalidArgument, id)
		}
		capSet[id] = struct{}{}
	}

	return &SubdomainWorker[T]{
		subdomainID:     subdomainID,
		semiring:        s,
		guard:           guard,
		capturingStates: slices.Clone(capturingStates),
		capturingSet:    capSet,
		activeEdges:     make(map[directedEdgeKey]T),
	}, nil
}

// SubdomainID returns this worker's subdomain identifier.
func (w *SubdomainWorker[T]) SubdomainID() graph.SubdomainID {
	return w.subdomainID
}

// Sequence returns the latest emitted monotonic sequence number.
func (w *SubdomainWorker[T]) Sequence() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.sequence
}

// Ingest atomically applies one or more live edge updates, re-eliminates only
// this isolated subdomain onto CapturingStates, and returns the resulting
// compact M x M SubdomainDelta[T].
func (w *SubdomainWorker[T]) Ingest(ctx context.Context, updates ...EdgeUpdate[T]) (SubdomainDelta[T], error) {
	if ctx == nil {
		return SubdomainDelta[T]{}, fmt.Errorf("%w: context must not be nil", ErrInvalidArgument)
	}
	if len(updates) == 0 {
		return SubdomainDelta[T]{}, fmt.Errorf("%w: at least one EdgeUpdate is required", ErrInvalidArgument)
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	for _, upd := range updates {
		_, srcCap := w.capturingSet[upd.SourceNode]
		_, dstCap := w.capturingSet[upd.TargetNode]
		if srcCap && dstCap {
			return SubdomainDelta[T]{}, ErrBoundaryEdgeInWorker
		}
	}

	// Stage into a candidate edge map so guard failures leave live state untouched.
	nextEdges := maps.Clone(w.activeEdges)
	for _, upd := range updates {
		nextEdges[directedEdgeKey{source: upd.SourceNode, target: upd.TargetNode}] = upd.Weight
	}

	localEdges := make([]reducer.SemiringEdge[T], 0, len(nextEdges))
	for key, weight := range nextEdges {
		localEdges = append(localEdges, reducer.SemiringEdge[T]{
			SourceNode: key.source,
			TargetNode: key.target,
			Weight:     weight,
		})
	}

	res, err := reducer.ReduceSemiringToCapturingStates(
		ctx,
		w.semiring,
		reducer.SemiringGraph[T]{
			CapturingStates: w.capturingStates,
			Edges:           localEdges,
		},
		w.guard,
	)
	if err != nil {
		return SubdomainDelta[T]{}, err
	}

	w.activeEdges = nextEdges
	w.sequence++

	return SubdomainDelta[T]{
		SubdomainID:          w.subdomainID,
		Sequence:             w.sequence,
		BoundaryContribution: cloneMatrix(res.Values),
	}, nil
}

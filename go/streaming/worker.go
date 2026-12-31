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
	rig             semiring.Semiring[T]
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
	rig semiring.Semiring[T],
	guard reducer.SemiringGuard[T],
	capturingStates graph.CapturingStates,
) (*SubdomainWorker[T], error) {
	if subdomainID == "" {
		return nil, fmt.Errorf("%w: subdomainID must be non-empty", ErrInvalidArgument)
	}
	if rig == nil {
		return nil, fmt.Errorf("%w: rig must not be nil", ErrInvalidArgument)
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
		rig:             rig,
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

// ActiveEdgeCount returns the number of live non-zero directed edges currently
// stored in this worker's subdomain.
func (w *SubdomainWorker[T]) ActiveEdgeCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.activeEdges)
}

// Ingest atomically applies one or more live edge updates, re-eliminates only
// this isolated subdomain onto CapturingStates, and returns the resulting
// compact M x M SubdomainDelta[T].
//
// Replace-vs-Accumulate Contract:
//   - Ingest uses LAST-WRITE-WINS (replace) semantics per directed edge
//     (SourceNode, TargetNode): each EdgeUpdate overwrites that edge's current
//     weight rather than adding into it with rig.Plus. This matches live-state
//     domains such as current link latency (TropicalMinPlus), link capacity
//     (Bottleneck), or SDF firing periods (Divisibility).
//   - If your domain requires ACCUMULATION over a stream of raw events — for
//     example, counting microservice RPC transitions or LLM tool calls over a
//     sliding window to build a Markov transition matrix (SumProduct) or
//     accumulating lineage provenance across multiple observed queries
//     (Provenance) — the caller (or upstream go/adapter / go/measurement
//     windowing layer) is responsible for maintaining the windowed running
//     tally/aggregate and passing the resulting edge weight to Ingest.
//
// Dynamic Graph Construction & Deletion:
//   - Internal nodes do not need to be declared up front; any new internal
//     NodeID referenced by an EdgeUpdate enters the subdomain automatically.
//   - Passing Weight == rig.Zero() deletes the directed edge from activeEdges
//     (rather than storing a tombstoned Zero entry), freeing memory when
//     ephemeral internal nodes or links disappear.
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
	zero := w.rig.Zero()
	for _, upd := range updates {
		key := directedEdgeKey{source: upd.SourceNode, target: upd.TargetNode}
		if upd.Weight == zero {
			// Evict Zero weights instead of keeping tombstones so ephemeral
			// internal nodes/edges do not cause unbounded map growth.
			delete(nextEdges, key)
			continue
		}
		nextEdges[key] = upd.Weight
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
		w.rig,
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

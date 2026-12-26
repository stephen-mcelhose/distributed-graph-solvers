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
// its local subgraph on live edge updates, and emits compact M x M SubdomainDelta[T]
// messages without communicating with sibling workers.
type SubdomainWorker[T comparable] struct {
	mu              sync.Mutex
	subdomainID     graph.SubdomainID
	semiring        semiring.Semiring[T]
	subtractive     semiring.SubtractiveSemiring[T]
	hasSubtractive  bool
	guard           reducer.SemiringGuard[T]
	capturingStates graph.CapturingStates
	capturingSet    map[graph.NodeID]struct{}
	decayPolicy     DecayPolicy
	blend           func(prev, observed T, alpha float64) T
	validateWeight  func(T) error
	nodeSubdomains  map[graph.NodeID]graph.SubdomainID
	publisher       DeltaPublisher[T]

	// Local edge state: latest/EWMA map or sliding ring buffer.
	activeEdges      map[directedEdgeKey]T
	slidingRing      []EdgeUpdate[T]
	sequence         uint64
	lastContribution [][]T
}

// NewSubdomainWorker validates configuration once at the public boundary and
// constructs an isolated SubdomainWorker[T].
func NewSubdomainWorker[T comparable](cfg WorkerConfig[T]) (*SubdomainWorker[T], error) {
	if cfg.SubdomainID == "" {
		return nil, fmt.Errorf("%w: SubdomainID must be non-empty", ErrInvalidConfig)
	}
	if cfg.Semiring == nil {
		return nil, fmt.Errorf("%w: Semiring must not be nil", ErrInvalidConfig)
	}
	if len(cfg.CapturingStates) == 0 {
		return nil, fmt.Errorf("%w: CapturingStates must be non-empty", ErrInvalidConfig)
	}
	capSet := make(map[graph.NodeID]struct{}, len(cfg.CapturingStates))
	for _, id := range cfg.CapturingStates {
		if _, dup := capSet[id]; dup {
			return nil, fmt.Errorf("%w: duplicate CapturingState %d", ErrInvalidConfig, id)
		}
		capSet[id] = struct{}{}
	}
	if err := validateDecayPolicy(cfg.DecayPolicy, cfg.Blend != nil); err != nil {
		return nil, err
	}

	sub, hasSub := any(cfg.Semiring).(semiring.SubtractiveSemiring[T])
	m := len(cfg.CapturingStates)

	return &SubdomainWorker[T]{
		subdomainID:      cfg.SubdomainID,
		semiring:         cfg.Semiring,
		subtractive:      sub,
		hasSubtractive:   hasSub,
		guard:            cfg.Guard,
		capturingStates:  slices.Clone(cfg.CapturingStates),
		capturingSet:     capSet,
		decayPolicy:      cfg.DecayPolicy,
		blend:            cfg.Blend,
		validateWeight:   cfg.ValidateWeight,
		nodeSubdomains:   maps.Clone(cfg.NodeSubdomains),
		publisher:        cfg.Publisher,
		activeEdges:      make(map[directedEdgeKey]T),
		lastContribution: newZeroMatrix(m, cfg.Semiring.Zero()),
	}, nil
}

func validateDecayPolicy(p DecayPolicy, hasBlend bool) error {
	switch p.Mode {
	case DecayModeLatest:
		return nil
	case DecayModeSlidingCount:
		if p.WindowSize <= 0 {
			return fmt.Errorf("%w: DecayModeSlidingCount requires WindowSize > 0", ErrInvalidConfig)
		}
		return nil
	case DecayModeEWMA:
		if !(0.0 < p.Alpha && p.Alpha <= 1.0) {
			return fmt.Errorf("%w: DecayModeEWMA requires Alpha in (0, 1]", ErrInvalidConfig)
		}
		if !hasBlend {
			return fmt.Errorf("%w: DecayModeEWMA requires a non-nil Blend function", ErrInvalidConfig)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown DecayMode %d", ErrInvalidConfig, p.Mode)
	}
}

// SubdomainID returns the worker's owning subdomain identifier.
func (w *SubdomainWorker[T]) SubdomainID() graph.SubdomainID {
	return w.subdomainID
}

// Sequence returns the latest emitted monotonic sequence number.
func (w *SubdomainWorker[T]) Sequence() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.sequence
}

// Ingest applies a single live edge observation, re-eliminates this isolated
// subdomain onto CapturingStates, and returns (and optionally publishes) the
// resulting compact M x M SubdomainDelta[T].
func (w *SubdomainWorker[T]) Ingest(ctx context.Context, update EdgeUpdate[T]) (SubdomainDelta[T], error) {
	return w.IngestBatch(ctx, []EdgeUpdate[T]{update})
}

// IngestBatch applies a batch of live edge observations atomically (validating
// all updates before mutating state), re-eliminates the local subdomain once,
// and emits a single SubdomainDelta[T].
func (w *SubdomainWorker[T]) IngestBatch(ctx context.Context, updates []EdgeUpdate[T]) (SubdomainDelta[T], error) {
	if ctx == nil {
		return SubdomainDelta[T]{}, fmt.Errorf("%w: context must not be nil", ErrInvalidConfig)
	}
	if len(updates) == 0 {
		return SubdomainDelta[T]{}, fmt.Errorf("%w: updates slice must be non-empty", ErrInvalidConfig)
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	// 1. Validate every update up front so an invalid or backdoor edge never mutates live state.
	for _, upd := range updates {
		if err := w.validateEdgeUpdate(upd); err != nil {
			return SubdomainDelta[T]{}, err
		}
	}

	// 2. Stage local edge state into a candidate snapshot, then run local reduction
	//    before committing state so guard failures also leave worker state untouched.
	nextEdges, nextRing := w.stageUpdates(updates)
	localEdges := w.buildLocalEdges(nextEdges, nextRing)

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

	// 3. Commit staged state and emit monotonic SubdomainDelta.
	w.activeEdges = nextEdges
	w.slidingRing = nextRing
	w.sequence++

	var contribDelta [][]T
	if w.hasSubtractive {
		m := len(w.capturingStates)
		contribDelta = make([][]T, m)
		for i := range m {
			row := make([]T, m)
			for j := range m {
				row[j] = w.subtractive.Sub(res.Values[i][j], w.lastContribution[i][j])
			}
			contribDelta[i] = row
		}
	}
	w.lastContribution = cloneMatrix(res.Values)

	delta := SubdomainDelta[T]{
		SubdomainID:          w.subdomainID,
		Sequence:             w.sequence,
		BoundaryContribution: cloneMatrix(res.Values),
		ContributionDelta:    contribDelta,
		EliminationPasses:    res.EliminationPasses,
	}

	if w.publisher != nil {
		if err := w.publisher.Publish(ctx, delta); err != nil {
			return delta, err
		}
	}
	return delta, nil
}

func (w *SubdomainWorker[T]) validateEdgeUpdate(upd EdgeUpdate[T]) error {
	if w.validateWeight != nil {
		if err := w.validateWeight(upd.Weight); err != nil {
			return err
		}
	}
	_, srcCap := w.capturingSet[upd.SourceNode]
	_, dstCap := w.capturingSet[upd.TargetNode]
	if srcCap && dstCap {
		return ErrBoundaryEdgeInWorker
	}
	if !srcCap {
		if owner, known := w.nodeSubdomains[upd.SourceNode]; known && owner != w.subdomainID {
			return &BackdoorEdgeError{
				WorkerSubdomain: w.subdomainID,
				ForeignNode:     upd.SourceNode,
				ForeignOwner:    owner,
			}
		}
	}
	if !dstCap {
		if owner, known := w.nodeSubdomains[upd.TargetNode]; known && owner != w.subdomainID {
			return &BackdoorEdgeError{
				WorkerSubdomain: w.subdomainID,
				ForeignNode:     upd.TargetNode,
				ForeignOwner:    owner,
			}
		}
	}
	return nil
}

func (w *SubdomainWorker[T]) stageUpdates(updates []EdgeUpdate[T]) (map[directedEdgeKey]T, []EdgeUpdate[T]) {
	switch w.decayPolicy.Mode {
	case DecayModeSlidingCount:
		nextRing := make([]EdgeUpdate[T], len(w.slidingRing), len(w.slidingRing)+len(updates))
		copy(nextRing, w.slidingRing)
		nextRing = append(nextRing, updates...)
		if len(nextRing) > w.decayPolicy.WindowSize {
			nextRing = nextRing[len(nextRing)-w.decayPolicy.WindowSize:]
		}
		return w.activeEdges, nextRing
	case DecayModeEWMA:
		nextEdges := maps.Clone(w.activeEdges)
		for _, upd := range updates {
			key := directedEdgeKey{source: upd.SourceNode, target: upd.TargetNode}
			if prev, exists := nextEdges[key]; exists {
				nextEdges[key] = w.blend(prev, upd.Weight, w.decayPolicy.Alpha)
			} else {
				nextEdges[key] = upd.Weight
			}
		}
		return nextEdges, w.slidingRing
	default: // DecayModeLatest
		nextEdges := maps.Clone(w.activeEdges)
		for _, upd := range updates {
			key := directedEdgeKey{source: upd.SourceNode, target: upd.TargetNode}
			nextEdges[key] = upd.Weight
		}
		return nextEdges, w.slidingRing
	}
}

func (w *SubdomainWorker[T]) buildLocalEdges(
	active map[directedEdgeKey]T,
	ring []EdgeUpdate[T],
) []reducer.SemiringEdge[T] {
	if w.decayPolicy.Mode == DecayModeSlidingCount {
		edges := make([]reducer.SemiringEdge[T], len(ring))
		for i, upd := range ring {
			edges[i] = reducer.SemiringEdge[T]{
				SourceNode: upd.SourceNode,
				TargetNode: upd.TargetNode,
				Weight:     upd.Weight,
			}
		}
		return edges
	}
	edges := make([]reducer.SemiringEdge[T], 0, len(active))
	for key, weight := range active {
		edges = append(edges, reducer.SemiringEdge[T]{
			SourceNode: key.source,
			TargetNode: key.target,
			Weight:     weight,
		})
	}
	return edges
}

// Package streaming provides stateful, share-nothing online Schur/Kleene
// boundary reduction over partitioned operational graphs.
//
// Each SubdomainWorker[T] owns one isolated internal subdomain Y_k, re-eliminates
// only its local subgraph on live edge updates, and publishes a compact M x M
// SubdomainDelta[T] (~1.2 KB for M <= 12) over a transport-agnostic DeltaTransport[T].
// The exact same worker and coordinator code runs on one machine (InMemoryTransport[T])
// or across machines (network adapters in Issue #24).
package streaming

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

var (
	// ErrInvalidConfig is returned when worker or coordinator configuration fails boundary validation.
	ErrInvalidConfig = errors.New("streaming: invalid configuration")
	// ErrInvalidDelta is returned when a SubdomainDelta has malformed dimensions or sequence 0.
	ErrInvalidDelta = errors.New("streaming: invalid subdomain delta")
	// ErrBoundaryEdgeInWorker is returned when a direct CapturingState -> CapturingState edge
	// is ingested into a SubdomainWorker instead of BoundaryCoordinator.UpdateBoundaryEdge.
	ErrBoundaryEdgeInWorker = errors.New("streaming: direct boundary-to-boundary edge belongs on BoundaryCoordinator")
	// ErrNonBoundaryEdgeInCoordinator is returned when UpdateBoundaryEdge receives a non-capturing node.
	ErrNonBoundaryEdgeInCoordinator = errors.New("streaming: UpdateBoundaryEdge requires both endpoints in CapturingStates")
	// ErrTransportClosed is returned when publishing to a closed DeltaTransport.
	ErrTransportClosed = errors.New("streaming: delta transport is closed")
)

// BackdoorEdgeError is returned when a SubdomainWorker ingests an edge touching
// an internal node owned by a different subdomain.
type BackdoorEdgeError struct {
	WorkerSubdomain graph.SubdomainID
	ForeignNode     graph.NodeID
	ForeignOwner    graph.SubdomainID
}

func (e *BackdoorEdgeError) Error() string {
	return fmt.Sprintf(
		"streaming: backdoor edge in subdomain %q references node %d owned by subdomain %q",
		e.WorkerSubdomain, e.ForeignNode, e.ForeignOwner,
	)
}

// EdgeUpdate represents a single live directed edge weight observation.
type EdgeUpdate[T comparable] struct {
	ObservedAt time.Time
	SourceNode graph.NodeID
	TargetNode graph.NodeID
	Weight     T
}

// DecayMode controls how a SubdomainWorker updates and ages its local edges.
type DecayMode int

const (
	// DecayModeLatest replaces the active weight for directed edge (SourceNode, TargetNode)
	// with the latest observed weight (supports weights increasing or decreasing cleanly).
	DecayModeLatest DecayMode = iota
	// DecayModeSlidingCount retains the last WindowSize edge observations in a ring buffer
	// and combines active observations for each directed edge using Semiring.Plus.
	DecayModeSlidingCount
	// DecayModeEWMA blends previous and newly observed weights using Alpha in (0, 1]
	// via WorkerConfig.Blend.
	DecayModeEWMA
)

// DecayPolicy configures how historical observations age inside a SubdomainWorker.
type DecayPolicy struct {
	Mode       DecayMode
	Alpha      float64 // EWMA learning rate in (0, 1] (required for DecayModeEWMA)
	WindowSize int     // ring buffer capacity > 0 (required for DecayModeSlidingCount)
}

// LinearBlendFloat64 is a ready-to-use EWMA blender for float64 semirings:
// (1 - alpha)*prev + alpha*observed.
func LinearBlendFloat64(prev, observed, alpha float64) float64 {
	return (1.0-alpha)*prev + alpha*observed
}

// SubdomainDelta is the compact M x M boundary update emitted by a SubdomainWorker.
type SubdomainDelta[T comparable] struct {
	SubdomainID          graph.SubdomainID
	Sequence             uint64 // strictly monotonic per subdomain (1, 2, 3, ...)
	BoundaryContribution [][]T  // full M x M contribution V_k from this subdomain
	ContributionDelta    [][]T  // optional V_new - V_old for SubtractiveSemiring[T] O(M^2) fast path
	EliminationPasses    int
}

// DeltaPublisher publishes compact M x M subdomain boundary updates.
type DeltaPublisher[T comparable] interface {
	Publish(ctx context.Context, delta SubdomainDelta[T]) error
}

// DeltaSubscriber receives compact M x M subdomain boundary updates.
type DeltaSubscriber[T comparable] interface {
	Subscribe(ctx context.Context) (<-chan SubdomainDelta[T], error)
}

// DeltaTransport combines publish/subscribe so the exact same worker & coordinator
// code runs either on one machine (InMemoryTransport) or across machines (Issue #24).
type DeltaTransport[T comparable] interface {
	DeltaPublisher[T]
	DeltaSubscriber[T]
	Close() error
}

// WorkerConfig configures an isolated SubdomainWorker[T].
type WorkerConfig[T comparable] struct {
	SubdomainID     graph.SubdomainID
	Semiring        semiring.Semiring[T]
	Guard           reducer.SemiringGuard[T]
	CapturingStates graph.CapturingStates
	DecayPolicy     DecayPolicy
	// Blend combines (prev, observed, alpha) when DecayPolicy.Mode == DecayModeEWMA.
	Blend func(prev, observed T, alpha float64) T
	// ValidateWeight optionally rejects domain-invalid weights (e.g., NaN/Inf) on Ingest.
	ValidateWeight func(T) error
	// NodeSubdomains optionally maps known internal nodes to their owning SubdomainID
	// so backdoor edges referencing foreign subdomains fail fast on Ingest.
	NodeSubdomains map[graph.NodeID]graph.SubdomainID
	// Publisher optionally publishes each emitted SubdomainDelta onto a DeltaTransport.
	Publisher DeltaPublisher[T]
}

// CoordinatorConfig configures a BoundaryCoordinator[T].
type CoordinatorConfig[T comparable] struct {
	Semiring        semiring.Semiring[T]
	CapturingStates graph.CapturingStates
	// ResumInterval triggers an exact A ⊕ ⨁_k V_k re-sum every N incremental delta
	// applications to prevent floating-point cancellation drift (T-12).
	// Defaults to 256 when <= 0.
	ResumInterval uint64
	// ValidateWeight optionally rejects domain-invalid boundary edge weights on UpdateBoundaryEdge.
	ValidateWeight func(T) error
}

type directedEdgeKey struct {
	source graph.NodeID
	target graph.NodeID
}

func cloneMatrix[T comparable](src [][]T) [][]T {
	if src == nil {
		return nil
	}
	dst := make([][]T, len(src))
	for i := range src {
		dst[i] = make([]T, len(src[i]))
		copy(dst[i], src[i])
	}
	return dst
}

func newZeroMatrix[T comparable](size int, zero T) [][]T {
	mat := make([][]T, size)
	for i := range size {
		row := make([]T, size)
		for j := range size {
			row[j] = zero
		}
		mat[i] = row
	}
	return mat
}

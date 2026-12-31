// Package streaming provides stateful, share-nothing online Schur/Kleene
// boundary reduction over partitioned operational graphs.
//
// It exposes two pure, transport-agnostic state machines for any driver to call:
//   - SubdomainWorker[T]: owns one subdomain's edges, re-reduces only that
//     subdomain on live EdgeUpdate[T]s, and returns a compact M x M SubdomainDelta[T].
//   - BoundaryCoordinator[T]: caches each subdomain's latest SubdomainDelta[T]
//     (dropping stale/duplicate sequence numbers) and combines them into a live
//     M x M Snapshot().
//
// Locally, a driver calls worker.Ingest(...) -> coord.ApplyDelta(delta) directly
// or across goroutines via a Go channel (see Example_concurrentDriver). Across
// machines (Issue #24), the exact same worker and coordinator sit behind HTTP,
// gRPC, NATS, or Kafka handlers with zero changes to solver logic.
package streaming

import (
	"errors"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

var (
	// ErrInvalidArgument is returned when constructor or ingest arguments fail boundary validation.
	ErrInvalidArgument = errors.New("streaming: invalid argument")
	// ErrInvalidDelta is returned when a SubdomainDelta has malformed dimensions or sequence 0.
	ErrInvalidDelta = errors.New("streaming: invalid subdomain delta")
	// ErrBoundaryEdgeInWorker is returned when a direct CapturingState -> CapturingState edge
	// is ingested into a SubdomainWorker instead of BoundaryCoordinator.UpdateBoundaryEdge.
	ErrBoundaryEdgeInWorker = errors.New("streaming: direct boundary-to-boundary edge belongs on BoundaryCoordinator")
	// ErrNonBoundaryEdgeInCoordinator is returned when UpdateBoundaryEdge receives a non-capturing node.
	ErrNonBoundaryEdgeInCoordinator = errors.New("streaming: UpdateBoundaryEdge requires both endpoints in CapturingStates")
)

// EdgeUpdate represents a live directed edge weight observation.
type EdgeUpdate[T comparable] struct {
	SourceNode graph.NodeID
	TargetNode graph.NodeID
	Weight     T
}

// SubdomainDelta is the compact M x M boundary summary emitted by a SubdomainWorker.
type SubdomainDelta[T comparable] struct {
	SubdomainID          graph.SubdomainID
	Sequence             uint64 // strictly monotonic per subdomain (1, 2, 3, ...)
	BoundaryContribution [][]T  // full M x M contribution V_k from this subdomain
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

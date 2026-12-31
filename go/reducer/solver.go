package reducer

import (
	"context"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Graph is the sparse directed graph with designated boundary CapturingStates
// and optional Subdomains.
type Graph[T comparable] = SemiringGraph[T]

// Result is the M×M reduced boundary operator over CapturingStates.
type Result[T any] = SemiringReductionResult[T]

// At returns the reduced boundary entry from src to dst if both nodes belong
// to r.CapturingStates and r.Values is aligned with r.CapturingStates.
func (r SemiringReductionResult[T]) At(src, dst graph.NodeID) (T, bool) {
	var zero T
	row := slices.Index(r.CapturingStates, src)
	col := slices.Index(r.CapturingStates, dst)
	if row < 0 || col < 0 || row >= len(r.Values) || col >= len(r.Values[row]) {
		return zero, false
	}
	return r.Values[row][col], true
}

// Solver is the bound algebraic rig and pivot guard used to reduce a Graph onto
// its CapturingStates.
//
// Safety:
//   - Rig (and any inner Base/SemiringA/SemiringB fields) must be non-nil.
//   - Use domain New*Solver() constructors for guarded or combinator rigs;
//     zero-value Solver{} is only safe for Boolean, Bottleneck, Provenance, and Regexp.
//   - Ingestion/boundary preconditions (e.g., MacroHyperperiodOverflows for
//     Divisibility) remain the caller's responsibility before calling Reduce.
type Solver[T comparable, R semiring.Semiring[T]] struct {
	Rig   R
	Guard SemiringGuard[T]
}

// Reduce eliminates all interior (non-CapturingStates) nodes in g and returns
// the exact M×M boundary operator over g.CapturingStates.
func (s Solver[T, R]) Reduce(ctx context.Context, g Graph[T]) (Result[T], error) {
	if len(g.Subdomains) > 0 {
		return ReduceSemiringAcrossSubdomains(ctx, s.Rig, g, s.Guard)
	}
	return ReduceSemiringToCapturingStates(ctx, s.Rig, g, s.Guard)
}

// ToEdges lifts a reduced M×M boundary operator into sparse edges, omitting rig.Zero().
func (s Solver[T, R]) ToEdges(res Result[T]) ([]SemiringEdge[T], error) {
	return SemiringReductionResultToEdges(s.Rig, res)
}

// AsGraph wraps a single Result[T] as a Graph[T] pinned to res.CapturingStates
// for downstream reduction.
func (s Solver[T, R]) AsGraph(res Result[T], subdomains map[graph.NodeID]graph.SubdomainID) (Graph[T], error) {
	return SemiringReductionResultToSemiringGraph(s.Rig, res, subdomains)
}

// Merge combines multiple reduced subsystem operators and direct cross-boundary
// edges into a higher-order Graph[T] pinned to topCapturingStates.
func (s Solver[T, R]) Merge(
	topCapturingStates graph.CapturingStates,
	subsystems []Result[T],
	directEdges []SemiringEdge[T],
	regionSubdomains []graph.SubdomainID,
) (Graph[T], error) {
	return MergeSemiringReductions(s.Rig, topCapturingStates, subsystems, directEdges, regionSubdomains)
}

// Compose merges multiple reduced subsystem operators onto topCapturingStates
// and immediately runs the next-level Reduce.
func (s Solver[T, R]) Compose(
	ctx context.Context,
	topCapturingStates graph.CapturingStates,
	subsystems []Result[T],
	directEdges []SemiringEdge[T],
	regionSubdomains []graph.SubdomainID,
) (Result[T], error) {
	g, err := s.Merge(topCapturingStates, subsystems, directEdges, regionSubdomains)
	if err != nil {
		return Result[T]{}, err
	}
	return s.Reduce(ctx, g)
}

package reducer

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// SemiringReductionResultToEdges lifts a reduced M×M boundary operator into
// sparse SemiringEdge[T] entries, skipping entries equal to rig.Zero() and
// preserving non-zero diagonal self-loops (u, u).
//
// It returns an error if rig is nil, res.CapturingStates contains duplicates, or
// res.Values dimensions do not match res.CapturingStates.
func SemiringReductionResultToEdges[T comparable](
	rig semiring.Semiring[T],
	res SemiringReductionResult[T],
) ([]SemiringEdge[T], error) {
	if rig == nil {
		return nil, errors.New("semiring cannot be nil")
	}
	m := len(res.CapturingStates)
	if len(res.Values) != m {
		return nil, fmt.Errorf("reduction result has %d rows, expected %d", len(res.Values), m)
	}
	seen := make(map[graph.NodeID]struct{}, m)
	for _, id := range res.CapturingStates {
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("duplicate capturing state %d", id)
		}
		seen[id] = struct{}{}
	}

	zero := rig.Zero()
	edges := make([]SemiringEdge[T], 0, m*m)
	for r := range m {
		if len(res.Values[r]) != m {
			return nil, fmt.Errorf("reduction result row %d has %d columns, expected %d", r, len(res.Values[r]), m)
		}
		src := res.CapturingStates[r]
		for c := range m {
			w := res.Values[r][c]
			if w == zero {
				continue
			}
			edges = append(edges, SemiringEdge[T]{
				SourceNode: src,
				TargetNode: res.CapturingStates[c],
				Weight:     w,
			})
		}
	}
	return edges, nil
}

// SemiringReductionResultToSemiringGraph lifts a reduced boundary operator into
// a standalone SemiringGraph[T] pinned to res.CapturingStates (for chaining
// solver outputs into downstream reducers), defensively cloning CapturingStates
// and subdomains.
func SemiringReductionResultToSemiringGraph[T comparable](
	rig semiring.Semiring[T],
	res SemiringReductionResult[T],
	subdomains map[graph.NodeID]graph.SubdomainID,
) (SemiringGraph[T], error) {
	edges, err := SemiringReductionResultToEdges(rig, res)
	if err != nil {
		return SemiringGraph[T]{}, err
	}
	return SemiringGraph[T]{
		CapturingStates: slices.Clone(res.CapturingStates),
		Edges:           edges,
		Subdomains:      maps.Clone(subdomains),
	}, nil
}

// MergeSemiringReductions combines multiple reduced subsystem operators with
// direct cross-boundary / bus edges into a single higher-order SemiringGraph[T]
// pinned to topCapturingStates (e.g., X_bus in 2-level hierarchical reduction).
//
// If regionSubdomains is non-empty, its length MUST equal len(subsystemResults),
// and every non-top node in subsystemResults[i].CapturingStates is tagged with
// regionSubdomains[i] (failing fast if two subsystems assign conflicting
// SubdomainIDs to the same non-top node).
func MergeSemiringReductions[T comparable](
	rig semiring.Semiring[T],
	topCapturingStates graph.CapturingStates,
	subsystemResults []SemiringReductionResult[T],
	directEdges []SemiringEdge[T],
	regionSubdomains []graph.SubdomainID,
) (SemiringGraph[T], error) {
	if rig == nil {
		return SemiringGraph[T]{}, errors.New("semiring cannot be nil")
	}
	if len(regionSubdomains) > 0 && len(regionSubdomains) != len(subsystemResults) {
		return SemiringGraph[T]{}, fmt.Errorf(
			"regionSubdomains length %d must match subsystemResults length %d",
			len(regionSubdomains), len(subsystemResults),
		)
	}

	topSet := nodeSetFromSlice(topCapturingStates)
	var subdomains map[graph.NodeID]graph.SubdomainID
	if len(regionSubdomains) > 0 {
		subdomains = make(map[graph.NodeID]graph.SubdomainID)
	}

	mergedEdges := make([]SemiringEdge[T], 0, len(directEdges))
	mergedEdges = append(mergedEdges, directEdges...)

	for i, res := range subsystemResults {
		lifted, err := SemiringReductionResultToEdges(rig, res)
		if err != nil {
			return SemiringGraph[T]{}, fmt.Errorf("subsystem %d: %w", i, err)
		}
		mergedEdges = append(mergedEdges, lifted...)
		if len(regionSubdomains) > 0 {
			if err := tagSubsystemNodes(subdomains, res.CapturingStates, topSet, regionSubdomains[i]); err != nil {
				return SemiringGraph[T]{}, fmt.Errorf("subsystem %d: %w", i, err)
			}
		}
	}

	return SemiringGraph[T]{
		CapturingStates: slices.Clone(topCapturingStates),
		Edges:           mergedEdges,
		Subdomains:      subdomains,
	}, nil
}

func tagSubsystemNodes(
	subdomains map[graph.NodeID]graph.SubdomainID,
	nodes graph.CapturingStates,
	topSet map[graph.NodeID]struct{},
	subID graph.SubdomainID,
) error {
	for _, nodeID := range nodes {
		if _, isTop := topSet[nodeID]; isTop {
			continue
		}
		if prev, exists := subdomains[nodeID]; exists && prev != subID {
			return fmt.Errorf("non-top node %d assigned to conflicting subdomains %q and %q", nodeID, prev, subID)
		}
		subdomains[nodeID] = subID
	}
	return nil
}

// MustSemiringReductionResultToEdges is like SemiringReductionResultToEdges but
// panics if an error occurs. Intended for tests, benchmarks, and statically
// verified solver chains.
func MustSemiringReductionResultToEdges[T comparable](
	rig semiring.Semiring[T],
	res SemiringReductionResult[T],
) []SemiringEdge[T] {
	edges, err := SemiringReductionResultToEdges(rig, res)
	if err != nil {
		panic(err)
	}
	return edges
}

// MustSemiringReductionResultToSemiringGraph is like
// SemiringReductionResultToSemiringGraph but panics if an error occurs.
func MustSemiringReductionResultToSemiringGraph[T comparable](
	rig semiring.Semiring[T],
	res SemiringReductionResult[T],
	subdomains map[graph.NodeID]graph.SubdomainID,
) SemiringGraph[T] {
	g, err := SemiringReductionResultToSemiringGraph(rig, res, subdomains)
	if err != nil {
		panic(err)
	}
	return g
}

// MustMergeSemiringReductions is like MergeSemiringReductions but panics if an
// error occurs.
func MustMergeSemiringReductions[T comparable](
	rig semiring.Semiring[T],
	topCapturingStates graph.CapturingStates,
	subsystemResults []SemiringReductionResult[T],
	directEdges []SemiringEdge[T],
	regionSubdomains []graph.SubdomainID,
) SemiringGraph[T] {
	g, err := MergeSemiringReductions(rig, topCapturingStates, subsystemResults, directEdges, regionSubdomains)
	if err != nil {
		panic(err)
	}
	return g
}

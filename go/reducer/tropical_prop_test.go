package reducer

import (
	"math"
	"testing"

	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// referenceFloydWarshallOverInternal computes exact (min, +) shortest-path costs
// between capturing states [0..m-1] using only internal nodes [m..n-1] as intermediates.
func referenceFloydWarshallOverInternal(n, m int, edges []graph.Edge) [][]float64 {
	dist := make([][]float64, n)
	for i := range n {
		dist[i] = make([]float64, n)
		for j := range n {
			dist[i][j] = math.Inf(1)
		}
	}
	for _, edge := range edges {
		r := int(edge.SourceNode) - 1
		c := int(edge.TargetNode) - 1
		dist[r][c] = min(dist[r][c], edge.Weight)
	}
	for k := m; k < n; k++ {
		for i := range n {
			if math.IsInf(dist[i][k], 1) {
				continue
			}
			for j := range n {
				dist[i][j] = min(dist[i][j], dist[i][k]+dist[k][j])
			}
		}
	}
	out := make([][]float64, m)
	for i := range m {
		out[i] = dist[i][:m]
	}
	return out
}

func drawTropicalWeight(rt *rapid.T, maxWeight float64) float64 {
	if rapid.Float64Range(0, 1).Draw(rt, "zero") < 0.1 {
		return 0.0
	}
	return rapid.Float64Range(0.0, maxWeight).Draw(rt, "weight")
}

func drawRandomTropicalEdges(rt *rapid.T, n int, subdomains map[graph.NodeID]graph.SubdomainID) []graph.Edge {
	var edges []graph.Edge
	for i := 1; i <= n; i++ {
		for j := 1; j <= n; j++ {
			if isCrossSubdomainTropicalPair(graph.NodeID(i), graph.NodeID(j), subdomains) {
				continue
			}
			if rapid.Float64Range(0, 1).Draw(rt, "present") < 0.35 {
				edges = append(edges, graph.Edge{
					SourceNode: graph.NodeID(i),
					TargetNode: graph.NodeID(j),
					Weight:     drawTropicalWeight(rt, 20.0),
				})
			}
		}
	}
	return edges
}

func isCrossSubdomainTropicalPair(src, dst graph.NodeID, subdomains map[graph.NodeID]graph.SubdomainID) bool {
	if len(subdomains) == 0 {
		return false
	}
	srcSub, srcOK := subdomains[src]
	dstSub, dstOK := subdomains[dst]
	return srcOK && dstOK && srcSub != dstSub
}

func assertTropicalParity(rt *rapid.T, want, got [][]float64) {
	for r := range want {
		for c := range want[r] {
			if math.IsInf(want[r][c], 1) {
				if !math.IsInf(got[r][c], 1) {
					rt.Fatalf("cell (%d,%d): want +Inf, got %v", r, c, got[r][c])
				}
				continue
			}
			if math.Abs(want[r][c]-got[r][c]) > 1e-11 {
				rt.Fatalf("cell (%d,%d): want %v, got %v", r, c, want[r][c], got[r][c])
			}
		}
	}
}

func TestProperty_TropicalMatchesReferenceFloydWarshall(t *testing.T) {
	stateReducer, err := NewStateReducer(DefaultConditioningPolicy())
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(rt *rapid.T) {
		m := rapid.IntRange(1, 5).Draw(rt, "m")
		internalCount := rapid.IntRange(1, 9).Draw(rt, "internalCount")
		n := m + internalCount

		capturing := make(graph.CapturingStates, m)
		for i := range m {
			capturing[i] = graph.NodeID(i + 1)
		}

		edges := drawRandomTropicalEdges(rt, n, nil)
		systemGraph := graph.SystemGraph{
			DatasetID:       "prop_tropical_fw",
			OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
			CapturingStates: capturing,
			Edges:           edges,
		}

		got, reduceErr := stateReducer.ReduceToCapturingStates(t.Context(), systemGraph)
		if reduceErr != nil {
			rt.Fatalf("unexpected error on non-negative tropical graph: %v", reduceErr)
		}

		want := referenceFloydWarshallOverInternal(n, m, edges)
		assertTropicalParity(rt, want, got.Values)
	})
}

func TestProperty_TropicalSubdomainsMatchSequential(t *testing.T) {
	stateReducer, err := NewStateReducer(DefaultConditioningPolicy())
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(rt *rapid.T) {
		m := rapid.IntRange(2, 4).Draw(rt, "m")
		subACount := rapid.IntRange(1, 5).Draw(rt, "subACount")
		subBCount := rapid.IntRange(1, 5).Draw(rt, "subBCount")
		n := m + subACount + subBCount

		capturing := make(graph.CapturingStates, m)
		for i := range m {
			capturing[i] = graph.NodeID(i + 1)
		}

		subdomains := make(map[graph.NodeID]graph.SubdomainID, subACount+subBCount)
		for i := m + 1; i <= m+subACount; i++ {
			subdomains[graph.NodeID(i)] = "subA"
		}
		for i := m + subACount + 1; i <= n; i++ {
			subdomains[graph.NodeID(i)] = "subB"
		}

		systemGraph := graph.SystemGraph{
			DatasetID:       "prop_tropical_subdomains",
			OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
			CapturingStates: capturing,
			Subdomains:      subdomains,
			Edges:           drawRandomTropicalEdges(rt, n, subdomains),
		}

		seq, seqErr := stateReducer.ReduceToCapturingStates(t.Context(), systemGraph)
		if seqErr != nil {
			rt.Fatalf("sequential tropical reduction failed: %v", seqErr)
		}
		par, parErr := stateReducer.ReduceAcrossSubdomains(t.Context(), systemGraph)
		if parErr != nil {
			rt.Fatalf("parallel tropical reduction failed: %v", parErr)
		}
		assertTropicalParity(rt, seq.Values, par.Values)
	})
}

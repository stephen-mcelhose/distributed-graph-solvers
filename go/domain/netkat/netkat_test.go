package netkat_test

import (
	"context"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/netkat"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestVerifyReachability_Properties(t *testing.T) {
	t.Run("MUST match reference BFS reachability across arbitrary switch graphs", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			const n = 5 // boundary {0, 1}, interior {2, 3, 4}
			var adj [n][n]bool
			var rules []netkat.Rule
			for i := range n {
				for j := range n {
					if rapid.IntRange(0, 3).Draw(rt, "edge") == 0 {
						adj[i][j] = true
						rules = append(rules, netkat.Rule{Source: graph.NodeID(i), Target: graph.NodeID(j)})
					}
				}
			}

			got, err := netkat.VerifyReachability(context.Background(), netkat.PolicyGraph{
				BoundaryPorts: graph.CapturingStates{0, 1},
				Rules:         rules,
			})
			require.NoError(rt, err)

			// BFS using only internal transit nodes {2, 3, 4} between boundary endpoints.
			for src := range 2 {
				for dst := range 2 {
					want := bfsViaInterior(adj, src, dst)
					actual, ok := got.CanReach(graph.NodeID(src), graph.NodeID(dst))
					require.True(rt, ok)
					require.Equal(rt, want, actual)
				}
			}
		})
	})
}

func TestSynthesizePathExpressions_Properties(t *testing.T) {
	t.Run("MUST reject reserved empty-language sentinel in rule labels", func(t *testing.T) {
		_, err := netkat.SynthesizePathExpressions(context.Background(), netkat.PolicyGraph{
			BoundaryPorts: graph.CapturingStates{0, 1},
			Rules:         []netkat.Rule{{Source: 0, Target: 1, Label: "∅"}},
		})
		require.ErrorContains(t, err, "reserved empty-language sentinel")
	})
}

func bfsViaInterior(adj [5][5]bool, src, dst int) bool {
	if adj[src][dst] {
		return true
	}
	var visited [5]bool
	var queue []int
	for k := 2; k < 5; k++ {
		if adj[src][k] {
			visited[k] = true
			queue = append(queue, k)
		}
	}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if adj[curr][dst] {
			return true
		}
		for next := 2; next < 5; next++ {
			if adj[curr][next] && !visited[next] {
				visited[next] = true
				queue = append(queue, next)
			}
		}
	}
	return false
}

package netkat_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/netkat"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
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

			got, err := netkat.VerifyReachability(t.Context(), netkat.PolicyGraph{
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

	t.Run("MUST reject cross-zone backdoor forwarding rules with SemiringBackdoorEdgesError", func(t *testing.T) {
		var bdErr *reducer.SemiringBackdoorEdgesError[bool]
		_, err := netkat.VerifyReachability(t.Context(), netkat.PolicyGraph{
			BoundaryPorts: graph.CapturingStates{0, 1},
			Rules: []netkat.Rule{
				{Source: 0, Target: 10},
				{Source: 10, Target: 20},
				{Source: 20, Target: 1},
			},
			Zones: map[graph.NodeID]graph.SubdomainID{10: "zA", 20: "zB"},
		})
		require.ErrorAs(t, err, &bdErr)
	})
}

func TestSynthesizePathExpressions_Properties(t *testing.T) {
	t.Run("MUST reject reserved empty-language sentinel in rule labels", func(t *testing.T) {
		_, err := netkat.SynthesizePathExpressions(t.Context(), netkat.PolicyGraph{
			BoundaryPorts: graph.CapturingStates{0, 1},
			Rules:         []netkat.Rule{{Source: 0, Target: 1, Label: "∅"}},
		})
		require.ErrorContains(t, err, "reserved empty-language sentinel")
	})

	t.Run("MUST synthesize Kleene star closure over interior self-loops and report unknown ports as false", func(t *testing.T) {
		got, err := netkat.SynthesizePathExpressions(t.Context(), netkat.PolicyGraph{
			BoundaryPorts: graph.CapturingStates{0, 1},
			Rules: []netkat.Rule{
				{Source: 0, Target: 10, Label: "a"},
				{Source: 10, Target: 10, Label: "b"},
				{Source: 10, Target: 1, Label: "c"},
			},
		})
		require.NoError(t, err)
		expr, ok := got.PathExpression(0, 1)
		require.True(t, ok)
		require.Equal(t, "a(b)*c", expr)

		_, ok = got.PathExpression(999, 1)
		require.False(t, ok)
	})

	t.Run("MUST reject reserved regex metacharacters in rule labels", func(t *testing.T) {
		for _, bad := range []string{"a|b", "(a)", "a*", "a("} {
			_, err := netkat.SynthesizePathExpressions(t.Context(), netkat.PolicyGraph{
				BoundaryPorts: graph.CapturingStates{0, 1},
				Rules:         []netkat.Rule{{Source: 0, Target: 1, Label: bad}},
			})
			require.ErrorIs(t, err, netkat.ErrInvalidRuleLabel, "label=%q", bad)
		}
	})

	t.Run("MUST satisfy Regexp-to-Boolean support homomorphism across arbitrary switch graphs", func(t *testing.T) {
		// Verified support homomorphism: PathExpression(u, v) != "∅" iff CanReach(u, v)
		// (Anderson et al. 2014, https://doi.org/10.1145/2535838.2535862).
		ctx := t.Context()
		rapid.Check(t, func(rt *rapid.T) {
			const n = 4 // boundary {0, 1}, interior {2, 3}
			var rules []netkat.Rule
			for i := range n {
				for j := range n {
					if rapid.IntRange(0, 3).Draw(rt, "edge") == 0 {
						rules = append(rules, netkat.Rule{
							Source: graph.NodeID(i),
							Target: graph.NodeID(j),
							Label:  "e",
						})
					}
				}
			}
			pg := netkat.PolicyGraph{
				BoundaryPorts: graph.CapturingStates{0, 1},
				Rules:         rules,
			}
			reach, err := netkat.VerifyReachability(ctx, pg)
			require.NoError(rt, err)
			exprs, err := netkat.SynthesizePathExpressions(ctx, pg)
			require.NoError(rt, err)

			for src := range 2 {
				for dst := range 2 {
					canReach, ok1 := reach.CanReach(graph.NodeID(src), graph.NodeID(dst))
					expr, ok2 := exprs.PathExpression(graph.NodeID(src), graph.NodeID(dst))
					require.True(rt, ok1 && ok2)
					require.Equal(rt, canReach, expr != "∅")
				}
			}
		})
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

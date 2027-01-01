package routing_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestReduceShortestPaths_Properties(t *testing.T) {
	t.Run("MUST reject non-finite link weights at entry", func(t *testing.T) {
		for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			top := routing.Topology{
				BoundaryRouters: graph.CapturingStates{0, 1},
				Links:           []routing.Link{{Source: 0, Target: 1, Weight: bad}},
			}
			_, err := routing.ReduceShortestPaths(t.Context(), top)
			require.ErrorContains(t, err, "non-finite weight")
		}
	})

	t.Run("MUST reject negative interior cycles with NegativeCycleError", func(t *testing.T) {
		top := routing.Topology{
			BoundaryRouters: graph.CapturingStates{0, 1},
			Links: []routing.Link{
				{Source: 0, Target: 10, Weight: 1},
				{Source: 10, Target: 11, Weight: -3},
				{Source: 11, Target: 10, Weight: 1},
				{Source: 11, Target: 1, Weight: 1},
			},
		}
		var negErr *reducer.NegativeCycleError
		_, err := routing.ReduceShortestPaths(t.Context(), top)
		require.ErrorAs(t, err, &negErr)
	})

	t.Run("MUST match reference Floyd-Warshall across arbitrary non-negative topologies", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			const n = 5 // 2 boundary {0, 1}, 3 internal {2, 3, 4}
			var dist [n][n]float64
			for i := range n {
				for j := range n {
					dist[i][j] = math.Inf(1)
				}
			}
			var links []routing.Link
			for i := range n {
				for j := range n {
					if rapid.IntRange(0, 2).Draw(rt, "skip") == 0 {
						continue
					}
					w := rapid.Float64Range(0.0, 50.0).Draw(rt, "w")
					links = append(links, routing.Link{Source: graph.NodeID(i), Target: graph.NodeID(j), Weight: w})
					dist[i][j] = min(dist[i][j], w)
				}
			}
			// Reference Floyd-Warshall eliminating only internal nodes {2, 3, 4}.
			for k := 2; k < n; k++ {
				for i := range n {
					for j := range n {
						dist[i][j] = min(dist[i][j], dist[i][k]+dist[k][j])
					}
				}
			}

			got, err := routing.ReduceShortestPaths(t.Context(), routing.Topology{
				BoundaryRouters: graph.CapturingStates{0, 1},
				Links:           links,
			})
			require.NoError(rt, err)

			for i := range 2 {
				for j := range 2 {
					val, ok := got.At(graph.NodeID(i), graph.NodeID(j))
					require.True(rt, ok)
					assertFloatEq(rt, dist[i][j], val, 1e-9)
				}
			}
		})
	})
}

func TestReduceWidestPaths_Properties(t *testing.T) {
	t.Run("MUST reject negative or non-finite capacities at entry", func(t *testing.T) {
		for _, bad := range []float64{-1.0, math.NaN(), math.Inf(1), math.Inf(-1)} {
			top := routing.Topology{
				BoundaryRouters: graph.CapturingStates{0, 1},
				Links:           []routing.Link{{Source: 0, Target: 1, Weight: bad}},
			}
			_, err := routing.ReduceWidestPaths(t.Context(), top)
			require.ErrorContains(t, err, "non-negative weight")
		}
	})

	t.Run("MUST match reference max-min closure across arbitrary topologies", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			const n = 5
			var capMat [n][n]float64
			var links []routing.Link
			for i := range n {
				for j := range n {
					if rapid.IntRange(0, 2).Draw(rt, "skip") == 0 {
						continue
					}
					w := rapid.Float64Range(0.0, 100.0).Draw(rt, "cap")
					links = append(links, routing.Link{Source: graph.NodeID(i), Target: graph.NodeID(j), Weight: w})
					capMat[i][j] = max(capMat[i][j], w)
				}
			}
			for k := 2; k < n; k++ {
				for i := range n {
					for j := range n {
						capMat[i][j] = max(capMat[i][j], min(capMat[i][k], capMat[k][j]))
					}
				}
			}

			got, err := routing.ReduceWidestPaths(t.Context(), routing.Topology{
				BoundaryRouters: graph.CapturingStates{0, 1},
				Links:           links,
			})
			require.NoError(rt, err)

			for i := range 2 {
				for j := range 2 {
					val, ok := got.At(graph.NodeID(i), graph.NodeID(j))
					require.True(rt, ok)
					assertFloatEq(rt, capMat[i][j], val, 1e-12)
				}
			}
		})
	})
}

func TestReduceLowestCostFewestHops_Properties(t *testing.T) {
	t.Run("MUST reject negative or non-finite link weights at entry", func(t *testing.T) {
		for _, bad := range []float64{-0.5, math.NaN(), math.Inf(1), math.Inf(-1)} {
			top := routing.Topology{
				BoundaryRouters: graph.CapturingStates{0, 1},
				Links:           []routing.Link{{Source: 0, Target: 1, Weight: bad}},
			}
			_, err := routing.ReduceLowestCostFewestHops(t.Context(), top)
			require.ErrorContains(t, err, "non-negative weight")
		}
	})

	t.Run("MUST match unzoned reduction when disjoint Zones are provided", func(t *testing.T) {
		links := []routing.Link{
			{Source: 0, Target: 10, Weight: 2},
			{Source: 10, Target: 11, Weight: 2},
			{Source: 11, Target: 1, Weight: 2},
			{Source: 0, Target: 20, Weight: 3},
			{Source: 20, Target: 1, Weight: 3},
		}
		seq, err := routing.ReduceShortestPaths(t.Context(), routing.Topology{
			BoundaryRouters: graph.CapturingStates{0, 1},
			Links:           links,
		})
		require.NoError(t, err)
		zoned, err := routing.ReduceShortestPaths(t.Context(), routing.Topology{
			BoundaryRouters: graph.CapturingStates{0, 1},
			Links:           links,
			Zones:           map[graph.NodeID]graph.SubdomainID{10: "zA", 11: "zA", 20: "zB"},
		})
		require.NoError(t, err)
		vSeq, _ := seq.At(0, 1)
		vZoned, _ := zoned.At(0, 1)
		require.InDelta(t, vSeq, vZoned, 1e-12)

		_, ok := seq.At(999, 1)
		require.False(t, ok)
	})

	t.Run("MUST break exact cost ties in favor of fewer hops", func(t *testing.T) {
		// Two paths from 0 -> 1 both have cost 6:
		//   3-hop path: 0 -2-> 10 -2-> 11 -2-> 1  (cost 6, hops 3)
		//   2-hop path: 0 -3-> 20 -3-> 1          (cost 6, hops 2) -- MUST win
		top := routing.Topology{
			BoundaryRouters: graph.CapturingStates{0, 1},
			Links: []routing.Link{
				{Source: 0, Target: 10, Weight: 2},
				{Source: 10, Target: 11, Weight: 2},
				{Source: 11, Target: 1, Weight: 2},
				{Source: 0, Target: 20, Weight: 3},
				{Source: 20, Target: 1, Weight: 3},
			},
			Zones: map[graph.NodeID]graph.SubdomainID{10: "zA", 11: "zA", 20: "zB"},
		}
		got, err := routing.ReduceLowestCostFewestHops(t.Context(), top)
		require.NoError(t, err)

		m, ok := got.At(0, 1)
		require.True(t, ok)
		require.InDelta(t, 6.0, m.Cost, 1e-12)
		require.InDelta(t, 2.0, m.Hops, 1e-12)
	})

	t.Run("MUST match lexicographic Floyd-Warshall across random non-negative topologies", func(t *testing.T) {
		// Verified lexicographic product shortest-distance closure
		// (Mohri 2002, https://doi.org/10.25596/jalc-2002-321).
		ctx := t.Context()
		rapid.Check(t, func(rt *rapid.T) {
			const n = 5 // boundary {0, 1}, interior {2, 3, 4}
			type pair struct{ cost, hops float64 }
			inf := pair{cost: math.Inf(1), hops: math.Inf(1)}
			better := func(a, b pair) bool {
				return a.cost < b.cost || (a.cost == b.cost && a.hops < b.hops)
			}
			var dist [n][n]pair
			for i := range n {
				for j := range n {
					dist[i][j] = inf
				}
			}
			var links []routing.Link
			for i := range n {
				for j := range n {
					if i == j {
						continue
					}
					if rapid.IntRange(0, 2).Draw(rt, "has_edge") == 0 {
						w := float64(rapid.IntRange(0, 5).Draw(rt, "w"))
						links = append(links, routing.Link{
							Source: graph.NodeID(i),
							Target: graph.NodeID(j),
							Weight: w,
						})
						cand := pair{cost: w, hops: 1}
						if better(cand, dist[i][j]) {
							dist[i][j] = cand
						}
					}
				}
			}
			// Reference closure eliminating only interior nodes k in {2, 3, 4}.
			for k := 2; k < n; k++ {
				for i := range n {
					for j := range n {
						if math.IsInf(dist[i][k].cost, 1) || math.IsInf(dist[k][j].cost, 1) {
							continue
						}
						cand := pair{
							cost: dist[i][k].cost + dist[k][j].cost,
							hops: dist[i][k].hops + dist[k][j].hops,
						}
						if better(cand, dist[i][j]) {
							dist[i][j] = cand
						}
					}
				}
			}

			got, err := routing.ReduceLowestCostFewestHops(ctx, routing.Topology{
				BoundaryRouters: graph.CapturingStates{0, 1},
				Links:           links,
			})
			require.NoError(rt, err)

			for src := range 2 {
				for dst := range 2 {
					m, ok := got.At(graph.NodeID(src), graph.NodeID(dst))
					require.True(rt, ok)
					assertFloatEq(rt, dist[src][dst].cost, m.Cost, 1e-9)
					assertFloatEq(rt, dist[src][dst].hops, m.Hops, 1e-9)
				}
			}
		})
	})
}

func assertFloatEq(rt *rapid.T, expected, actual, tol float64) {
	if math.IsInf(expected, 1) || math.IsInf(actual, 1) {
		require.True(rt, math.IsInf(expected, 1) && math.IsInf(actual, 1), "expected %v, got %v", expected, actual)
		return
	}
	require.InDelta(rt, expected, actual, tol)
}

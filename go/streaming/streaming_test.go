package streaming_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/streaming"
)

// TestStreaming_MUST_match_batch_reduction_across_semirings verifies Claim C-16
// (Batch-Stream Equivalence) across LinearField, Expectation, TropicalMinPlus,
// and Boolean.
func TestStreaming_MUST_match_batch_reduction_across_semirings(t *testing.T) {
	ctx := context.Background()

	t.Run("LinearField", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			s := semiring.LinearField{}
			guard := reducer.SumProductGuard()

			coord, err := streaming.NewBoundaryCoordinator(s, caps)
			require.NoError(rt, err)
			workerA, err := streaming.NewSubdomainWorker("sub-a", s, guard, caps)
			require.NoError(rt, err)
			workerB, err := streaming.NewSubdomainWorker("sub-b", s, guard, caps)
			require.NoError(rt, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]float64)

			w12 := rapid.Float64Range(0.0, 0.25).Draw(rt, "w12")
			require.NoError(rt, coord.UpdateBoundaryEdge(streaming.EdgeUpdate[float64]{
				SourceNode: 1, TargetNode: 2, Weight: w12,
			}))
			finalEdges[edgeKey{1, 2}] = w12

			steps := rapid.IntRange(4, 16).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				nodes, w := []graph.NodeID{1, 2, 3, 4}, workerA
				if !useA {
					nodes, w = []graph.NodeID{1, 2, 5, 6}, workerB
				}
				u := nodes[rapid.IntRange(0, 3).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 3).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = nodes[2]
				}
				wt := rapid.Float64Range(0.0, 0.2).Draw(rt, "wt")
				delta, err := w.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: u, TargetNode: v, Weight: wt})
				require.NoError(rt, err)
				applied, err := coord.ApplyDelta(delta)
				require.NoError(rt, err)
				require.True(rt, applied)
				finalEdges[edgeKey{u, v}] = wt
			}

			batchEdges := make([]reducer.SemiringEdge[float64], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[float64]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx, s, reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: batchEdges}, guard,
			)
			require.NoError(rt, err)

			snap := coord.Snapshot()
			for i := range 2 {
				for j := range 2 {
					require.InDelta(rt, batch.Values[i][j], snap.Values[i][j], 1e-11)
				}
			}
		})
	})

	t.Run("Expectation", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			s := semiring.Expectation{}
			guard := reducer.ExpectationGuard()

			coord, err := streaming.NewBoundaryCoordinator(s, caps)
			require.NoError(rt, err)
			workerA, err := streaming.NewSubdomainWorker("sub-a", s, guard, caps)
			require.NoError(rt, err)
			workerB, err := streaming.NewSubdomainWorker("sub-b", s, guard, caps)
			require.NoError(rt, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]semiring.ExpectationValue)

			steps := rapid.IntRange(4, 12).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				internal, w := graph.NodeID(3), workerA
				if !useA {
					internal, w = 4, workerB
				}
				nodes := []graph.NodeID{1, 2, internal}
				u := nodes[rapid.IntRange(0, 2).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 2).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = internal
				}
				wt := semiring.NewExpectationEdge(
					rapid.Float64Range(0.0, 0.25).Draw(rt, "prob"),
					rapid.Float64Range(0.0, 15.0).Draw(rt, "cost"),
				)
				delta, err := w.Ingest(ctx, streaming.EdgeUpdate[semiring.ExpectationValue]{
					SourceNode: u, TargetNode: v, Weight: wt,
				})
				require.NoError(rt, err)
				applied, err := coord.ApplyDelta(delta)
				require.NoError(rt, err)
				require.True(rt, applied)
				finalEdges[edgeKey{u, v}] = wt
			}

			batchEdges := make([]reducer.SemiringEdge[semiring.ExpectationValue], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[semiring.ExpectationValue]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx, s, reducer.SemiringGraph[semiring.ExpectationValue]{CapturingStates: caps, Edges: batchEdges}, guard,
			)
			require.NoError(rt, err)

			snap := coord.Snapshot()
			for i := range 2 {
				for j := range 2 {
					require.InDelta(rt, batch.Values[i][j].Probability, snap.Values[i][j].Probability, 1e-11)
					require.InDelta(rt, batch.Values[i][j].WeightedValue, snap.Values[i][j].WeightedValue, 1e-10)
				}
			}
		})
	})

	t.Run("TropicalMinPlus", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			s := semiring.TropicalMinPlus{}
			guard := reducer.TropicalMinPlusGuard()

			coord, err := streaming.NewBoundaryCoordinator(s, caps)
			require.NoError(rt, err)
			workerA, err := streaming.NewSubdomainWorker("sub-a", s, guard, caps)
			require.NoError(rt, err)
			workerB, err := streaming.NewSubdomainWorker("sub-b", s, guard, caps)
			require.NoError(rt, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]float64)

			steps := rapid.IntRange(4, 12).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				internal, w := graph.NodeID(3), workerA
				if !useA {
					internal, w = 4, workerB
				}
				nodes := []graph.NodeID{1, 2, internal}
				u := nodes[rapid.IntRange(0, 2).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 2).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = internal
				}
				wt := rapid.Float64Range(0.0, 20.0).Draw(rt, "wt")
				delta, err := w.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: u, TargetNode: v, Weight: wt})
				require.NoError(rt, err)
				applied, err := coord.ApplyDelta(delta)
				require.NoError(rt, err)
				require.True(rt, applied)
				finalEdges[edgeKey{u, v}] = wt
			}

			batchEdges := make([]reducer.SemiringEdge[float64], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[float64]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx, s, reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: batchEdges}, guard,
			)
			require.NoError(rt, err)

			snap := coord.Snapshot()
			for i := range 2 {
				for j := range 2 {
					if math.IsInf(batch.Values[i][j], 1) {
						require.True(rt, math.IsInf(snap.Values[i][j], 1))
					} else {
						require.InDelta(rt, batch.Values[i][j], snap.Values[i][j], 1e-11)
					}
				}
			}
		})
	})

	t.Run("Boolean", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			s := semiring.Boolean{}
			guard := reducer.SemiringGuard[bool]{}

			coord, err := streaming.NewBoundaryCoordinator(s, caps)
			require.NoError(rt, err)
			workerA, err := streaming.NewSubdomainWorker("sub-a", s, guard, caps)
			require.NoError(rt, err)
			workerB, err := streaming.NewSubdomainWorker("sub-b", s, guard, caps)
			require.NoError(rt, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]bool)

			steps := rapid.IntRange(4, 12).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				internal, w := graph.NodeID(3), workerA
				if !useA {
					internal, w = 4, workerB
				}
				nodes := []graph.NodeID{1, 2, internal}
				u := nodes[rapid.IntRange(0, 2).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 2).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = internal
				}
				wt := rapid.Bool().Draw(rt, "wt")
				delta, err := w.Ingest(ctx, streaming.EdgeUpdate[bool]{SourceNode: u, TargetNode: v, Weight: wt})
				require.NoError(rt, err)
				applied, err := coord.ApplyDelta(delta)
				require.NoError(rt, err)
				require.True(rt, applied)
				finalEdges[edgeKey{u, v}] = wt
			}

			batchEdges := make([]reducer.SemiringEdge[bool], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[bool]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx, s, reducer.SemiringGraph[bool]{CapturingStates: caps, Edges: batchEdges}, guard,
			)
			require.NoError(rt, err)
			require.Equal(rt, batch.Values, coord.Snapshot().Values)
		})
	})
}

// TestStreaming_MUST_have_zero_unbounded_drift_over_10000_updates verifies Claim C-18:
// 10,000 sequential updates including extreme +1e6 spikes stay drift-free (< 1e-14).
func TestStreaming_MUST_have_zero_unbounded_drift_over_10000_updates(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}
	s := semiring.LinearField{}
	guard := reducer.SumProductGuard()

	coord, err := streaming.NewBoundaryCoordinator(s, caps)
	require.NoError(t, err)
	worker, err := streaming.NewSubdomainWorker("sub-a", s, guard, caps)
	require.NoError(t, err)

	d0, err := worker.Ingest(ctx,
		streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 3, Weight: 0.5},
		streaming.EdgeUpdate[float64]{SourceNode: 3, TargetNode: 3, Weight: 0.25},
		streaming.EdgeUpdate[float64]{SourceNode: 3, TargetNode: 2, Weight: 0.5},
	)
	require.NoError(t, err)
	applied, err := coord.ApplyDelta(d0)
	require.NoError(t, err)
	require.True(t, applied)

	var lastWeight float64
	for step := range 10000 {
		if step%2 == 0 {
			lastWeight = 1e6 + float64(step%7)*1e-3
		} else {
			lastWeight = 0.1 + float64(step%11)*0.01
		}
		delta, err := worker.Ingest(ctx, streaming.EdgeUpdate[float64]{
			SourceNode: 1, TargetNode: 3, Weight: lastWeight,
		})
		require.NoError(t, err)
		applied, err := coord.ApplyDelta(delta)
		require.NoError(t, err)
		require.True(t, applied)
	}

	batch, err := reducer.ReduceSemiringToCapturingStates(
		ctx, s,
		reducer.SemiringGraph[float64]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[float64]{
				{SourceNode: 1, TargetNode: 3, Weight: lastWeight},
				{SourceNode: 3, TargetNode: 3, Weight: 0.25},
				{SourceNode: 3, TargetNode: 2, Weight: 0.5},
			},
		},
		guard,
	)
	require.NoError(t, err)

	snap := coord.Snapshot()
	for i := range 2 {
		for j := range 2 {
			require.InDelta(t, batch.Values[i][j], snap.Values[i][j], 1e-14)
		}
	}
}

// TestStreaming_MUST_handle_out_of_order_and_duplicate_deltas verifies Claim C-19:
// sequence idempotency, monotonicity, out-of-order safety, and cross-subdomain commutativity.
func TestStreaming_MUST_handle_out_of_order_and_duplicate_deltas(t *testing.T) {
	ctx := context.Background()

	rapid.Check(t, func(rt *rapid.T) {
		caps := graph.CapturingStates{1, 2}
		s := semiring.LinearField{}
		guard := reducer.SumProductGuard()

		workerA, err := streaming.NewSubdomainWorker("sub-a", s, guard, caps)
		require.NoError(rt, err)
		workerB, err := streaming.NewSubdomainWorker("sub-b", s, guard, caps)
		require.NoError(rt, err)

		var deltasA, deltasB []streaming.SubdomainDelta[float64]
		for range 3 {
			w := rapid.Float64Range(0.1, 0.4).Draw(rt, "wA")
			d, err := workerA.Ingest(ctx,
				streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 3, Weight: w},
				streaming.EdgeUpdate[float64]{SourceNode: 3, TargetNode: 2, Weight: 0.5},
			)
			require.NoError(rt, err)
			deltasA = append(deltasA, d)
		}
		for range 3 {
			w := rapid.Float64Range(0.1, 0.4).Draw(rt, "wB")
			d, err := workerB.Ingest(ctx,
				streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 4, Weight: w},
				streaming.EdgeUpdate[float64]{SourceNode: 4, TargetNode: 2, Weight: 0.5},
			)
			require.NoError(rt, err)
			deltasB = append(deltasB, d)
		}

		c1, err := streaming.NewBoundaryCoordinator(s, caps)
		require.NoError(rt, err)
		for _, d := range deltasA {
			applied, err := c1.ApplyDelta(d)
			require.NoError(rt, err)
			require.True(rt, applied)
		}
		for _, d := range deltasB {
			applied, err := c1.ApplyDelta(d)
			require.NoError(rt, err)
			require.True(rt, applied)
		}

		c2, err := streaming.NewBoundaryCoordinator(s, caps)
		require.NoError(rt, err)

		applied, err := c2.ApplyDelta(deltasB[2])
		require.NoError(rt, err)
		require.True(rt, applied)

		applied, err = c2.ApplyDelta(deltasB[0]) // stale seq 1 MUST be dropped
		require.NoError(rt, err)
		require.False(rt, applied)

		applied, err = c2.ApplyDelta(deltasB[2]) // duplicate seq 3 MUST be dropped
		require.NoError(rt, err)
		require.False(rt, applied)

		applied, err = c2.ApplyDelta(deltasA[0])
		require.NoError(rt, err)
		require.True(rt, applied)

		applied, err = c2.ApplyDelta(deltasA[2])
		require.NoError(rt, err)
		require.True(rt, applied)

		applied, err = c2.ApplyDelta(deltasA[1]) // stale seq 2 MUST be dropped
		require.NoError(rt, err)
		require.False(rt, applied)

		s1 := c1.Snapshot()
		s2 := c2.Snapshot()
		for i := range 2 {
			for j := range 2 {
				require.InDelta(rt, s1.Values[i][j], s2.Values[i][j], 1e-12)
			}
		}
	})
}

func TestStreaming_MUST_evict_zero_weight_edges_and_replace_existing_weights(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}
	rig := semiring.TropicalMinPlus{}

	worker, err := streaming.NewSubdomainWorker("sub-a", rig, reducer.TropicalMinPlusGuard(), caps)
	require.NoError(t, err)
	require.Equal(t, 0, worker.ActiveEdgeCount())

	// Build internal path 1 --(10)--> 10 --(5)--> 2 dynamically (cost = 15).
	d1, err := worker.Ingest(ctx,
		streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 10, Weight: 10},
		streaming.EdgeUpdate[float64]{SourceNode: 10, TargetNode: 2, Weight: 5},
	)
	require.NoError(t, err)
	require.Equal(t, 2, worker.ActiveEdgeCount())
	require.InDelta(t, 15.0, d1.BoundaryContribution[0][1], 1e-12)

	// Replace semantics: overwriting (1 -> 10) with 20 replaces 10 (cost = 25, not min(10, 20)+5).
	d2, err := worker.Ingest(ctx,
		streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 10, Weight: 20},
	)
	require.NoError(t, err)
	require.Equal(t, 2, worker.ActiveEdgeCount())
	require.InDelta(t, 25.0, d2.BoundaryContribution[0][1], 1e-12)

	// Evicting both edges with rig.Zero() (+Inf) MUST delete them from activeEdges
	// and restore the unreachable boundary contribution (+Inf).
	d3, err := worker.Ingest(ctx,
		streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 10, Weight: rig.Zero()},
		streaming.EdgeUpdate[float64]{SourceNode: 10, TargetNode: 2, Weight: rig.Zero()},
	)
	require.NoError(t, err)
	require.Equal(t, 0, worker.ActiveEdgeCount())
	require.True(t, math.IsInf(d3.BoundaryContribution[0][1], 1))
}

func TestStreaming_MUST_reject_invalid_inputs_without_mutating_state(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}

	worker, err := streaming.NewSubdomainWorker(
		"sub-a", semiring.TropicalMinPlus{}, reducer.TropicalMinPlusGuard(), caps,
	)
	require.NoError(t, err)

	_, err = worker.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 3, Weight: 5.0})
	require.NoError(t, err)
	require.Equal(t, uint64(1), worker.Sequence())

	// Direct boundary-to-boundary edge MUST fail on worker without advancing sequence.
	_, err = worker.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 2, Weight: 3.0})
	require.True(t, errors.Is(err, streaming.ErrBoundaryEdgeInWorker))
	require.Equal(t, uint64(1), worker.Sequence())

	// Negative self-loop rejected by guard MUST NOT mutate worker state.
	_, err = worker.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 3, TargetNode: 3, Weight: -1.0})
	require.Error(t, err)
	require.Equal(t, uint64(1), worker.Sequence())
}

func TestBoundaryCoordinator_MUST_accumulate_subdomains_deterministically(t *testing.T) {
	caps := graph.CapturingStates{1, 2}
	coord, err := streaming.NewBoundaryCoordinator[string](semiring.Provenance{}, caps)
	require.NoError(t, err)

	subs := []struct {
		id  graph.SubdomainID
		tag string
	}{
		{"sub-d", "pD"},
		{"sub-b", "pB"},
		{"sub-a", "pA"},
		{"sub-c", "pC"},
	}

	for _, sub := range subs {
		applied, err := coord.ApplyDelta(streaming.SubdomainDelta[string]{
			SubdomainID: sub.id,
			Sequence:    1,
			BoundaryContribution: [][]string{
				{"0", sub.tag},
				{"0", "0"},
			},
		})
		require.NoError(t, err)
		require.True(t, applied)
	}

	const want = "(((pA + pB) + pC) + pD)"
	for seq := uint64(2); seq <= 20; seq++ {
		applied, err := coord.ApplyDelta(streaming.SubdomainDelta[string]{
			SubdomainID: "sub-c",
			Sequence:    seq,
			BoundaryContribution: [][]string{
				{"0", "pC"},
				{"0", "0"},
			},
		})
		require.NoError(t, err)
		require.True(t, applied)
		require.Equal(t, want, coord.Snapshot().Values[0][1])
	}
}

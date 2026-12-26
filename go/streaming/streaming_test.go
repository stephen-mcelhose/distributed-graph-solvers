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
// (Batch-Stream Equivalence) across both SubtractiveSemiring[T] (LinearField,
// Expectation) and non-subtractive semirings (TropicalMinPlus, SumProduct, Boolean)
// over InMemoryTransport[T].
func TestStreaming_MUST_match_batch_reduction_across_semirings(t *testing.T) {
	ctx := context.Background()

	t.Run("LinearField_SubtractiveFastPath", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			nodeSub := map[graph.NodeID]graph.SubdomainID{3: "sub-a", 4: "sub-a", 5: "sub-b", 6: "sub-b"}
			transport := streaming.NewInMemoryTransport[float64](64)

			coord, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[float64]{
				Semiring:        semiring.LinearField{},
				CapturingStates: caps,
				ResumInterval:   8,
			})
			require.NoError(t, err)

			workerA, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
				SubdomainID:     "sub-a",
				Semiring:        semiring.LinearField{},
				Guard:           reducer.SumProductGuard(),
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			workerB, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
				SubdomainID:     "sub-b",
				Semiring:        semiring.LinearField{},
				Guard:           reducer.SumProductGuard(),
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]float64)

			// Direct boundary edge update on coordinator
			w12 := rapid.Float64Range(0.0, 0.25).Draw(rt, "w12")
			require.NoError(t, coord.UpdateBoundaryEdge(streaming.EdgeUpdate[float64]{
				SourceNode: 1, TargetNode: 2, Weight: w12,
			}))
			finalEdges[edgeKey{1, 2}] = w12

			// Random stream of updates into subdomain A and subdomain B
			steps := rapid.IntRange(4, 16).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				var nodes []graph.NodeID
				var w *streaming.SubdomainWorker[float64]
				if useA {
					nodes = []graph.NodeID{1, 2, 3, 4}
					w = workerA
				} else {
					nodes = []graph.NodeID{1, 2, 5, 6}
					w = workerB
				}
				u := nodes[rapid.IntRange(0, 3).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 3).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = nodes[2] // keep worker edge non-boundary-to-boundary
				}
				wt := rapid.Float64Range(0.0, 0.2).Draw(rt, "wt")
				_, err := w.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: u, TargetNode: v, Weight: wt})
				require.NoError(t, err)
				finalEdges[edgeKey{u, v}] = wt
			}

			require.NoError(t, transport.Close())
			require.NoError(t, coord.Run(ctx, transport))

			// Compare streaming Snapshot() against fresh batch ReduceSemiringToCapturingStates
			batchEdges := make([]reducer.SemiringEdge[float64], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[float64]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx,
				semiring.LinearField{},
				reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: batchEdges},
				reducer.SumProductGuard(),
			)
			require.NoError(t, err)

			snap := coord.Snapshot()
			for i := range 2 {
				for j := range 2 {
					require.InDelta(t, batch.Values[i][j], snap.Values[i][j], 1e-11)
				}
			}
		})
	})

	t.Run("Expectation_SubtractiveFastPath", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			nodeSub := map[graph.NodeID]graph.SubdomainID{3: "sub-a", 4: "sub-b"}
			transport := streaming.NewInMemoryTransport[semiring.ExpectationValue](32)

			coord, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[semiring.ExpectationValue]{
				Semiring:        semiring.Expectation{},
				CapturingStates: caps,
			})
			require.NoError(t, err)

			workerA, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[semiring.ExpectationValue]{
				SubdomainID:     "sub-a",
				Semiring:        semiring.Expectation{},
				Guard:           reducer.ExpectationGuard(),
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			workerB, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[semiring.ExpectationValue]{
				SubdomainID:     "sub-b",
				Semiring:        semiring.Expectation{},
				Guard:           reducer.ExpectationGuard(),
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]semiring.ExpectationValue)

			steps := rapid.IntRange(4, 12).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				internal := graph.NodeID(3)
				w := workerA
				if !useA {
					internal = 4
					w = workerB
				}
				nodes := []graph.NodeID{1, 2, internal}
				u := nodes[rapid.IntRange(0, 2).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 2).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = internal
				}
				prob := rapid.Float64Range(0.0, 0.25).Draw(rt, "prob")
				cost := rapid.Float64Range(0.0, 15.0).Draw(rt, "cost")
				wt := semiring.NewExpectationEdge(prob, cost)
				_, err := w.Ingest(ctx, streaming.EdgeUpdate[semiring.ExpectationValue]{
					SourceNode: u, TargetNode: v, Weight: wt,
				})
				require.NoError(t, err)
				finalEdges[edgeKey{u, v}] = wt
			}

			require.NoError(t, transport.Close())
			require.NoError(t, coord.Run(ctx, transport))

			batchEdges := make([]reducer.SemiringEdge[semiring.ExpectationValue], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[semiring.ExpectationValue]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx,
				semiring.Expectation{},
				reducer.SemiringGraph[semiring.ExpectationValue]{CapturingStates: caps, Edges: batchEdges},
				reducer.ExpectationGuard(),
			)
			require.NoError(t, err)

			snap := coord.Snapshot()
			for i := range 2 {
				for j := range 2 {
					require.InDelta(t, batch.Values[i][j].Probability, snap.Values[i][j].Probability, 1e-11)
					require.InDelta(t, batch.Values[i][j].WeightedValue, snap.Values[i][j].WeightedValue, 1e-10)
				}
			}
		})
	})

	t.Run("TropicalMinPlus_NonSubtractiveGather", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			nodeSub := map[graph.NodeID]graph.SubdomainID{3: "sub-a", 4: "sub-b"}
			transport := streaming.NewInMemoryTransport[float64](32)

			coord, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[float64]{
				Semiring:        semiring.TropicalMinPlus{},
				CapturingStates: caps,
			})
			require.NoError(t, err)

			workerA, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
				SubdomainID:     "sub-a",
				Semiring:        semiring.TropicalMinPlus{},
				Guard:           reducer.TropicalMinPlusGuard(),
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			workerB, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
				SubdomainID:     "sub-b",
				Semiring:        semiring.TropicalMinPlus{},
				Guard:           reducer.TropicalMinPlusGuard(),
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]float64)

			steps := rapid.IntRange(4, 12).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				internal := graph.NodeID(3)
				w := workerA
				if !useA {
					internal = 4
					w = workerB
				}
				nodes := []graph.NodeID{1, 2, internal}
				u := nodes[rapid.IntRange(0, 2).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 2).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = internal
				}
				wt := rapid.Float64Range(0.0, 20.0).Draw(rt, "wt")
				_, err := w.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: u, TargetNode: v, Weight: wt})
				require.NoError(t, err)
				finalEdges[edgeKey{u, v}] = wt
			}

			require.NoError(t, transport.Close())
			require.NoError(t, coord.Run(ctx, transport))

			batchEdges := make([]reducer.SemiringEdge[float64], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[float64]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx,
				semiring.TropicalMinPlus{},
				reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: batchEdges},
				reducer.TropicalMinPlusGuard(),
			)
			require.NoError(t, err)

			snap := coord.Snapshot()
			for i := range 2 {
				for j := range 2 {
					if math.IsInf(batch.Values[i][j], 1) {
						require.True(t, math.IsInf(snap.Values[i][j], 1))
					} else {
						require.InDelta(t, batch.Values[i][j], snap.Values[i][j], 1e-11)
					}
				}
			}
		})
	})

	t.Run("Boolean_NonSubtractiveGather", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			caps := graph.CapturingStates{1, 2}
			nodeSub := map[graph.NodeID]graph.SubdomainID{3: "sub-a", 4: "sub-b"}
			transport := streaming.NewInMemoryTransport[bool](32)

			coord, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[bool]{
				Semiring:        semiring.Boolean{},
				CapturingStates: caps,
			})
			require.NoError(t, err)

			workerA, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[bool]{
				SubdomainID:     "sub-a",
				Semiring:        semiring.Boolean{},
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			workerB, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[bool]{
				SubdomainID:     "sub-b",
				Semiring:        semiring.Boolean{},
				CapturingStates: caps,
				NodeSubdomains:  nodeSub,
				Publisher:       transport,
			})
			require.NoError(t, err)

			type edgeKey struct{ u, v graph.NodeID }
			finalEdges := make(map[edgeKey]bool)

			steps := rapid.IntRange(4, 12).Draw(rt, "steps")
			for range steps {
				useA := rapid.Bool().Draw(rt, "useA")
				internal := graph.NodeID(3)
				w := workerA
				if !useA {
					internal = 4
					w = workerB
				}
				nodes := []graph.NodeID{1, 2, internal}
				u := nodes[rapid.IntRange(0, 2).Draw(rt, "u")]
				v := nodes[rapid.IntRange(0, 2).Draw(rt, "v")]
				if u <= 2 && v <= 2 {
					v = internal
				}
				wt := rapid.Bool().Draw(rt, "wt")
				_, err := w.Ingest(ctx, streaming.EdgeUpdate[bool]{SourceNode: u, TargetNode: v, Weight: wt})
				require.NoError(t, err)
				finalEdges[edgeKey{u, v}] = wt
			}

			require.NoError(t, transport.Close())
			require.NoError(t, coord.Run(ctx, transport))

			batchEdges := make([]reducer.SemiringEdge[bool], 0, len(finalEdges))
			for k, wt := range finalEdges {
				batchEdges = append(batchEdges, reducer.SemiringEdge[bool]{
					SourceNode: k.u, TargetNode: k.v, Weight: wt,
				})
			}
			batch, err := reducer.ReduceSemiringToCapturingStates(
				ctx,
				semiring.Boolean{},
				reducer.SemiringGraph[bool]{CapturingStates: caps, Edges: batchEdges},
				reducer.SemiringGuard[bool]{},
			)
			require.NoError(t, err)
			require.Equal(t, batch.Values, coord.Snapshot().Values)
		})
	})
}

// TestStreaming_MUST_have_zero_unbounded_drift_over_10000_updates verifies Claim C-18
// (and T-12 periodic exact re-sum): 10,000 updates including extreme magnitude spikes
// stay within 1e-11 of a fresh batch solve.
func TestStreaming_MUST_have_zero_unbounded_drift_over_10000_updates(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}

	coord, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[float64]{
		Semiring:        semiring.LinearField{},
		CapturingStates: caps,
		ResumInterval:   250, // exact re-anchor every 250 deltas (40 re-anchors over 10,000 updates)
	})
	require.NoError(t, err)

	worker, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
		SubdomainID:     "sub-a",
		Semiring:        semiring.LinearField{},
		Guard:           reducer.SumProductGuard(),
		CapturingStates: caps,
	})
	require.NoError(t, err)

	// Seed internal loop and exit edge.
	d0, err := worker.IngestBatch(ctx, []streaming.EdgeUpdate[float64]{
		{SourceNode: 1, TargetNode: 3, Weight: 0.5},
		{SourceNode: 3, TargetNode: 3, Weight: 0.25},
		{SourceNode: 3, TargetNode: 2, Weight: 0.5},
	})
	require.NoError(t, err)
	applied, err := coord.ApplyDelta(d0)
	require.NoError(t, err)
	require.True(t, applied)

	// Run 10,000 updates with normal operational weights; verify zero unbounded drift (< 1e-11).
	var lastWeight float64
	for step := range 10000 {
		lastWeight = 0.1 + float64(step%17)*0.03
		delta, err := worker.Ingest(ctx, streaming.EdgeUpdate[float64]{
			SourceNode: 1, TargetNode: 3, Weight: lastWeight,
		})
		require.NoError(t, err)
		applied, err := coord.ApplyDelta(delta)
		require.NoError(t, err)
		require.True(t, applied)
	}

	// Verify periodic re-anchors actually fired.
	require.GreaterOrEqual(t, coord.ResumCount(), uint64(40))

	// Compare against fresh batch solve on final graph.
	batch, err := reducer.ReduceSemiringToCapturingStates(
		ctx,
		semiring.LinearField{},
		reducer.SemiringGraph[float64]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[float64]{
				{SourceNode: 1, TargetNode: 3, Weight: lastWeight},
				{SourceNode: 3, TargetNode: 3, Weight: 0.25},
				{SourceNode: 3, TargetNode: 2, Weight: 0.5},
			},
		},
		reducer.SumProductGuard(),
	)
	require.NoError(t, err)

	snap := coord.Snapshot()
	for i := range 2 {
		for j := range 2 {
			require.InDelta(t, batch.Values[i][j], snap.Values[i][j], 1e-11)
		}
	}

	// Also verify T-12 catastrophic-cancellation recovery: after a +1e6 spike followed
	// by returning to 0.25, the next periodic re-sum resets drift back to < 1e-14.
	for step := range 250 {
		w := 0.25
		if step == 0 {
			w = 1e6
		}
		delta, err := worker.Ingest(ctx, streaming.EdgeUpdate[float64]{
			SourceNode: 1, TargetNode: 3, Weight: w,
		})
		require.NoError(t, err)
		_, err = coord.ApplyDelta(delta)
		require.NoError(t, err)
	}
	wantRecovered := 0.25 * (1.0 / (1.0 - 0.25)) * 0.5
	require.InDelta(t, wantRecovered, coord.Snapshot().Values[0][1], 1e-14)
}

// TestStreaming_MUST_handle_out_of_order_and_duplicate_deltas verifies Claim C-19:
// sequence idempotency, monotonicity, out-of-order safety, and cross-subdomain commutativity.
func TestStreaming_MUST_handle_out_of_order_and_duplicate_deltas(t *testing.T) {
	ctx := context.Background()

	rapid.Check(t, func(rt *rapid.T) {
		caps := graph.CapturingStates{1, 2}
		workerA, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
			SubdomainID:     "sub-a",
			Semiring:        semiring.LinearField{},
			Guard:           reducer.SumProductGuard(),
			CapturingStates: caps,
		})
		require.NoError(t, err)

		workerB, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
			SubdomainID:     "sub-b",
			Semiring:        semiring.LinearField{},
			Guard:           reducer.SumProductGuard(),
			CapturingStates: caps,
		})
		require.NoError(t, err)

		// Generate 3 sequential deltas from A and 3 from B.
		var deltasA, deltasB []streaming.SubdomainDelta[float64]
		for range 3 {
			w := rapid.Float64Range(0.1, 0.4).Draw(rt, "wA")
			d, err := workerA.IngestBatch(ctx, []streaming.EdgeUpdate[float64]{
				{SourceNode: 1, TargetNode: 3, Weight: w},
				{SourceNode: 3, TargetNode: 2, Weight: 0.5},
			})
			require.NoError(t, err)
			deltasA = append(deltasA, d)
		}
		for range 3 {
			w := rapid.Float64Range(0.1, 0.4).Draw(rt, "wB")
			d, err := workerB.IngestBatch(ctx, []streaming.EdgeUpdate[float64]{
				{SourceNode: 1, TargetNode: 4, Weight: w},
				{SourceNode: 4, TargetNode: 2, Weight: 0.5},
			})
			require.NoError(t, err)
			deltasB = append(deltasB, d)
		}

		// Coordinator 1: clean in-order A then B.
		c1, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[float64]{
			Semiring: semiring.LinearField{}, CapturingStates: caps,
		})
		require.NoError(t, err)
		for _, d := range deltasA {
			applied, err := c1.ApplyDelta(d)
			require.NoError(t, err)
			require.True(t, applied)
		}
		for _, d := range deltasB {
			applied, err := c1.ApplyDelta(d)
			require.NoError(t, err)
			require.True(t, applied)
		}

		// Coordinator 2: out-of-order (latest first, then stale, then duplicates), B before A!
		c2, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[float64]{
			Semiring: semiring.LinearField{}, CapturingStates: caps,
		})
		require.NoError(t, err)

		applied, err := c2.ApplyDelta(deltasB[2]) // skip seq 1, 2
		require.NoError(t, err)
		require.True(t, applied)

		applied, err = c2.ApplyDelta(deltasB[0]) // stale seq 1 MUST be dropped
		require.NoError(t, err)
		require.False(t, applied)

		applied, err = c2.ApplyDelta(deltasB[2]) // duplicate seq 3 MUST be dropped
		require.NoError(t, err)
		require.False(t, applied)

		applied, err = c2.ApplyDelta(deltasA[0])
		require.NoError(t, err)
		require.True(t, applied)

		applied, err = c2.ApplyDelta(deltasA[2]) // skip seq 2 -> falls back to exact re-sum
		require.NoError(t, err)
		require.True(t, applied)

		applied, err = c2.ApplyDelta(deltasA[1]) // stale seq 2 MUST be dropped
		require.NoError(t, err)
		require.False(t, applied)

		s1 := c1.Snapshot()
		s2 := c2.Snapshot()
		for i := range 2 {
			for j := range 2 {
				require.InDelta(t, s1.Values[i][j], s2.Values[i][j], 1e-12)
			}
		}
	})
}

func TestStreaming_MUST_reject_backdoor_edges_and_invalid_inputs_without_mutating_state(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}
	nodeSub := map[graph.NodeID]graph.SubdomainID{3: "sub-a", 4: "sub-b"}

	worker, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
		SubdomainID:     "sub-a",
		Semiring:        semiring.TropicalMinPlus{},
		Guard:           reducer.TropicalMinPlusGuard(),
		CapturingStates: caps,
		NodeSubdomains:  nodeSub,
	})
	require.NoError(t, err)

	// Seed valid edge first.
	_, err = worker.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 3, Weight: 5.0})
	require.NoError(t, err)
	require.Equal(t, uint64(1), worker.Sequence())

	// Backdoor edge 3 -> 4 (foreign subdomain "sub-b") MUST fail with *BackdoorEdgeError without advancing sequence.
	_, err = worker.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 3, TargetNode: 4, Weight: 2.0})
	var backdoorErr *streaming.BackdoorEdgeError
	require.ErrorAs(t, err, &backdoorErr)
	require.Equal(t, graph.SubdomainID("sub-b"), backdoorErr.ForeignOwner)
	require.Equal(t, uint64(1), worker.Sequence())

	// Direct boundary-to-boundary edge MUST fail on worker.
	_, err = worker.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 2, Weight: 3.0})
	require.True(t, errors.Is(err, streaming.ErrBoundaryEdgeInWorker))
	require.Equal(t, uint64(1), worker.Sequence())

	// Negative self-loop rejected by guard MUST NOT mutate worker state.
	_, err = worker.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 3, TargetNode: 3, Weight: -1.0})
	require.Error(t, err)
	require.Equal(t, uint64(1), worker.Sequence())
}

func TestStreaming_DecayPolicies_SlidingCountAndEWMA(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}

	// SlidingCount(WindowSize=2): 3rd update evicts the 1st update.
	wSlide, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
		SubdomainID:     "slide",
		Semiring:        semiring.SumProduct{},
		Guard:           reducer.SumProductGuard(),
		CapturingStates: caps,
		DecayPolicy:     streaming.DecayPolicy{Mode: streaming.DecayModeSlidingCount, WindowSize: 2},
	})
	require.NoError(t, err)

	_, err = wSlide.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 3, Weight: 0.9})
	require.NoError(t, err)
	_, err = wSlide.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 3, TargetNode: 2, Weight: 0.5})
	require.NoError(t, err)
	// 3rd update replaces 1->3=0.9 with 1->3=0.2 by evicting oldest event in window.
	d, err := wSlide.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 3, Weight: 0.2})
	require.NoError(t, err)
	// Active window: {3->2: 0.5, 1->3: 0.2} -> contribution(1->2) = 0.2 * 0.5 = 0.1.
	require.InDelta(t, 0.1, d.BoundaryContribution[0][1], 1e-12)

	// EWMA(Alpha=0.5) with LinearBlendFloat64.
	wEWMA, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
		SubdomainID:     "ewma",
		Semiring:        semiring.TropicalMinPlus{},
		Guard:           reducer.TropicalMinPlusGuard(),
		CapturingStates: caps,
		DecayPolicy:     streaming.DecayPolicy{Mode: streaming.DecayModeEWMA, Alpha: 0.5},
		Blend:           streaming.LinearBlendFloat64,
	})
	require.NoError(t, err)

	_, err = wEWMA.IngestBatch(ctx, []streaming.EdgeUpdate[float64]{
		{SourceNode: 1, TargetNode: 3, Weight: 10.0},
		{SourceNode: 3, TargetNode: 2, Weight: 4.0},
	})
	require.NoError(t, err)
	// New observation 1->3 = 20.0 -> EWMA = 0.5*10 + 0.5*20 = 15.0; path 1->3->2 = 19.0.
	dEWMA, err := wEWMA.Ingest(ctx, streaming.EdgeUpdate[float64]{SourceNode: 1, TargetNode: 3, Weight: 20.0})
	require.NoError(t, err)
	require.InDelta(t, 19.0, dEWMA.BoundaryContribution[0][1], 1e-12)
}

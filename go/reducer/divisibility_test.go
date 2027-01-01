package reducer_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// All entries divide 720720 = lcm(1..16), guaranteeing lcm closure well below math.MaxUint64.
var boundedDivisors = []uint64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 15, 16, 20, 24, 30, 60}

func drawBoundedDivisor(rt *rapid.T, label string) uint64 {
	return rapid.SampledFrom(boundedDivisors).Draw(rt, label)
}

func TestDivisibility_MUST_preserve_scatter_gather_and_hierarchical_parity(t *testing.T) {
	ctx := context.Background()

	checkRig := func(t *testing.T, rig semiring.Semiring[uint64], guard reducer.SemiringGuard[uint64]) {
		t.Helper()
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 3).Draw(rt, "m")
			k1 := rapid.IntRange(1, 3).Draw(rt, "k1")
			k2 := rapid.IntRange(1, 3).Draw(rt, "k2")

			caps := make(graph.CapturingStates, m)
			for i := range m {
				caps[i] = graph.NodeID(i + 1)
			}

			sub1 := make([]graph.NodeID, k1)
			for i := range k1 {
				sub1[i] = graph.NodeID(100 + i)
			}
			sub2 := make([]graph.NodeID, k2)
			for i := range k2 {
				sub2[i] = graph.NodeID(200 + i)
			}

			var allEdges []reducer.SemiringEdge[uint64]
			var directEdges []reducer.SemiringEdge[uint64]
			var sub1Edges []reducer.SemiringEdge[uint64]
			var sub2Edges []reducer.SemiringEdge[uint64]

			// Direct boundary edges X <-> X
			for _, u := range caps {
				for _, v := range caps {
					if rapid.Bool().Draw(rt, "has_cap") {
						e := reducer.SemiringEdge[uint64]{SourceNode: u, TargetNode: v, Weight: drawBoundedDivisor(rt, "w_cap")}
						allEdges = append(allEdges, e)
						directEdges = append(directEdges, e)
					}
				}
			}

			// Isolated subdomain 1 edges (Y1 <-> Y1, X <-> Y1)
			nodes1 := append(append([]graph.NodeID{}, caps...), sub1...)
			for _, u := range nodes1 {
				for _, v := range nodes1 {
					if u <= graph.NodeID(m) && v <= graph.NodeID(m) {
						continue
					}
					if rapid.Bool().Draw(rt, "has_s1") {
						e := reducer.SemiringEdge[uint64]{SourceNode: u, TargetNode: v, Weight: drawBoundedDivisor(rt, "w_s1")}
						allEdges = append(allEdges, e)
						sub1Edges = append(sub1Edges, e)
					}
				}
			}

			// Isolated subdomain 2 edges (Y2 <-> Y2, X <-> Y2)
			nodes2 := append(append([]graph.NodeID{}, caps...), sub2...)
			for _, u := range nodes2 {
				for _, v := range nodes2 {
					if u <= graph.NodeID(m) && v <= graph.NodeID(m) {
						continue
					}
					if rapid.Bool().Draw(rt, "has_s2") {
						e := reducer.SemiringEdge[uint64]{SourceNode: u, TargetNode: v, Weight: drawBoundedDivisor(rt, "w_s2")}
						allEdges = append(allEdges, e)
						sub2Edges = append(sub2Edges, e)
					}
				}
			}

			subdomains := make(map[graph.NodeID]graph.SubdomainID, k1+k2)
			for _, id := range sub1 {
				subdomains[id] = "sub1"
			}
			for _, id := range sub2 {
				subdomains[id] = "sub2"
			}

			mono, err := reducer.ReduceSemiringToCapturingStates(ctx, rig, reducer.SemiringGraph[uint64]{
				CapturingStates: caps,
				Edges:           allEdges,
			}, guard)
			require.NoError(rt, err)

			scat, err := reducer.ReduceSemiringAcrossSubdomains(ctx, rig, reducer.SemiringGraph[uint64]{
				CapturingStates: caps,
				Edges:           allEdges,
				Subdomains:      subdomains,
			}, guard)
			require.NoError(rt, err)
			require.Equal(rt, mono.Values, scat.Values)

			// Hierarchical compose.go parity: reduce each subdomain independently, then merge with direct edges.
			r1, err := reducer.ReduceSemiringToCapturingStates(ctx, rig, reducer.SemiringGraph[uint64]{
				CapturingStates: caps,
				Edges:           sub1Edges,
			}, guard)
			require.NoError(rt, err)
			r2, err := reducer.ReduceSemiringToCapturingStates(ctx, rig, reducer.SemiringGraph[uint64]{
				CapturingStates: caps,
				Edges:           sub2Edges,
			}, guard)
			require.NoError(rt, err)

			merged, err := reducer.MergeSemiringReductions(
				rig,
				caps,
				[]reducer.SemiringReductionResult[uint64]{r1, r2},
				directEdges,
				nil,
			)
			require.NoError(rt, err)
			hier, err := reducer.ReduceSemiringToCapturingStates(ctx, rig, merged, guard)
			require.NoError(rt, err)
			require.Equal(rt, mono.Values, hier.Values)
		})
	}

	t.Run("Divisibility", func(t *testing.T) {
		checkRig(t, semiring.Divisibility{}, reducer.DivisibilityGuard())
	})
	t.Run("DualDivisibility", func(t *testing.T) {
		checkRig(t, semiring.DualDivisibility{}, reducer.DualDivisibilityGuard())
	})
}

func TestDivisibilityGuard_MUST_reject_uint64_lcm_overflow_on_pivot_pair(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}
	// Two large coprime uint64 values whose lcm overflows uint64.
	const a uint64 = math.MaxUint64
	const b uint64 = math.MaxUint64 - 1

	_, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Divisibility{}, reducer.SemiringGraph[uint64]{
		CapturingStates: caps,
		Edges: []reducer.SemiringEdge[uint64]{
			{SourceNode: 1, TargetNode: 10, Weight: 2},
			{SourceNode: 10, TargetNode: 11, Weight: a},
			{SourceNode: 11, TargetNode: 10, Weight: b},
			{SourceNode: 11, TargetNode: 2, Weight: 3},
		},
	}, reducer.DivisibilityGuard())
	require.Error(t, err)
	var overflowErr *reducer.IntegerOverflowError
	require.True(t, errors.As(err, &overflowErr), "expected IntegerOverflowError, got %v", err)
	require.Equal(t, "divisibility", overflowErr.Domain)
}

func TestDualDivisibilityGuard_MUST_reject_uint64_lcm_overflow_on_pivot_pair(t *testing.T) {
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}
	const a uint64 = math.MaxUint64
	const b uint64 = math.MaxUint64 - 1

	_, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.DualDivisibility{}, reducer.SemiringGraph[uint64]{
		CapturingStates: caps,
		Edges: []reducer.SemiringEdge[uint64]{
			{SourceNode: 1, TargetNode: 10, Weight: 2},
			{SourceNode: 10, TargetNode: 10, Weight: a},
			{SourceNode: 10, TargetNode: 11, Weight: b},
			{SourceNode: 11, TargetNode: 10, Weight: b},
			{SourceNode: 11, TargetNode: 2, Weight: 3},
		},
	}, reducer.DualDivisibilityGuard())
	require.Error(t, err)
	var overflowErr *reducer.IntegerOverflowError
	require.True(t, errors.As(err, &overflowErr), "expected IntegerOverflowError, got %v", err)
	require.Equal(t, "dual_divisibility", overflowErr.Domain)
}

func TestDivisibility_Worked3NodeElimination(t *testing.T) {
	ctx := context.Background()
	// Boundary {1, 3}, internal {2}:
	//   W[1->3] = 12, W[1->2] = 4, W[2->2] = 6, W[2->3] = 10
	// Detour: lcm(4, Star(6)=1, 10) = 20; Reduced boundary edge: gcd(12, 20) = 4.
	res, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Divisibility{}, reducer.SemiringGraph[uint64]{
		CapturingStates: graph.CapturingStates{1, 3},
		Edges: []reducer.SemiringEdge[uint64]{
			{SourceNode: 1, TargetNode: 3, Weight: 12},
			{SourceNode: 1, TargetNode: 2, Weight: 4},
			{SourceNode: 2, TargetNode: 2, Weight: 6},
			{SourceNode: 2, TargetNode: 3, Weight: 10},
		},
	}, reducer.DivisibilityGuard())
	require.NoError(t, err)
	require.Equal(t, uint64(4), res.Values[0][1])
}

func TestDivisibility_WorkedTwoBranchSDFPipeline(t *testing.T) {
	ctx := context.Background()
	const (
		source  graph.NodeID = 1
		sink    graph.NodeID = 2
		branchA graph.NodeID = 10
		branchB graph.NodeID = 20
	)
	caps := graph.CapturingStates{source, sink}

	// Branch A: source --(2)--> branchA --(4)--> sink
	// Branch B: source --(3)--> branchB --(6)--> sink
	edges := []reducer.SemiringEdge[uint64]{
		{SourceNode: source, TargetNode: branchA, Weight: 2},
		{SourceNode: branchA, TargetNode: sink, Weight: 4},
		{SourceNode: source, TargetNode: branchB, Weight: 3},
		{SourceNode: branchB, TargetNode: sink, Weight: 6},
	}

	// Divisibility: serial lcm(2,4)=4 and lcm(3,6)=6; parallel gcd(4,6)=2.
	divRes, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Divisibility{}, reducer.SemiringGraph[uint64]{
		CapturingStates: caps,
		Edges:           edges,
	}, reducer.DivisibilityGuard())
	require.NoError(t, err)
	require.Equal(t, uint64(2), divRes.Values[0][1])

	// DualDivisibility: serial gcd(2,4)=2 and gcd(3,6)=3; parallel lcm(2,3)=6.
	dualRes, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.DualDivisibility{}, reducer.SemiringGraph[uint64]{
		CapturingStates: caps,
		Edges:           edges,
	}, reducer.DualDivisibilityGuard())
	require.NoError(t, err)
	require.Equal(t, uint64(6), dualRes.Values[0][1])

	// Product[Divisibility, DualDivisibility] recovers both exact bounds (2, 6) in one pass.
	prodRig := semiring.Product[uint64, uint64]{
		SemiringA: semiring.Divisibility{},
		SemiringB: semiring.DualDivisibility{},
	}
	var prodEdges []reducer.SemiringEdge[semiring.Tuple[uint64, uint64]]
	for _, e := range edges {
		prodEdges = append(prodEdges, reducer.SemiringEdge[semiring.Tuple[uint64, uint64]]{
			SourceNode: e.SourceNode,
			TargetNode: e.TargetNode,
			Weight:     semiring.Tuple[uint64, uint64]{First: e.Weight, Second: e.Weight},
		})
	}
	prodRes, err := reducer.ReduceSemiringToCapturingStates(ctx, prodRig, reducer.SemiringGraph[semiring.Tuple[uint64, uint64]]{
		CapturingStates: caps,
		Edges:           prodEdges,
	}, reducer.SemiringGuard[semiring.Tuple[uint64, uint64]]{})
	require.NoError(t, err)
	require.Equal(t, semiring.Tuple[uint64, uint64]{First: 2, Second: 6}, prodRes.Values[0][1])

	// Parallel barrier join of pre-reduced branch hyperperiods (4 and 6) via DualDivisibility:
	// passthrough edge weight = dual.One() (0) so gcd(period, 0) = period,
	// yielding simultaneous barrier hyperperiod lcm(4, 6) = 12.
	dual := semiring.DualDivisibility{}
	barrierRes, err := reducer.ReduceSemiringToCapturingStates(ctx, dual, reducer.SemiringGraph[uint64]{
		CapturingStates: caps,
		Edges: []reducer.SemiringEdge[uint64]{
			{SourceNode: source, TargetNode: branchA, Weight: 4},
			{SourceNode: branchA, TargetNode: sink, Weight: dual.One()},
			{SourceNode: source, TargetNode: branchB, Weight: 6},
			{SourceNode: branchB, TargetNode: sink, Weight: dual.One()},
		},
	}, reducer.DualDivisibilityGuard())
	require.NoError(t, err)
	require.Equal(t, uint64(12), barrierRes.Values[0][1])
}

// Example_divisibilitySensorFusionScheduler demonstrates exact integer clock
// synchronization for a multi-rate Synchronous Dataflow (SDF) sensor-fusion
// pipeline (Lee & Messerschmitt 1987) with an internal KalmanFilter feedback loop.
//
// Branch 1 (Inertial): SensorBus --(4ms IMU)--> KalmanFilter --(6ms)--> ControlLoop
//
//	with internal KalmanFilter feedback loop (6ms).
//
// Branch 2 (Vision):   SensorBus --(10ms Camera)--> ObjectDetector --(15ms)--> ControlLoop.
func Example_divisibilitySensorFusionScheduler() {
	const (
		sensorBus      graph.NodeID = 1
		controlLoop    graph.NodeID = 2
		kalmanFilter   graph.NodeID = 10
		objectDetector graph.NodeID = 20
	)
	ctx := context.Background()
	caps := graph.CapturingStates{sensorBus, controlLoop}
	divisibility := semiring.Divisibility{}

	// Eliminate internal DSP stages (including the 6ms Kalman feedback loop) to
	// compute the coarsest base scheduler tick across both branches:
	//   Inertial branch hyperperiod = lcm(4, 6) = 12 ms
	//   Vision branch hyperperiod   = lcm(10, 15) = 30 ms
	//   Base polling clock          = gcd(12, 30) = 6 ms
	res, _ := reducer.ReduceSemiringToCapturingStates(ctx, divisibility, reducer.SemiringGraph[uint64]{
		CapturingStates: caps,
		Edges: []reducer.SemiringEdge[uint64]{
			{SourceNode: sensorBus, TargetNode: kalmanFilter, Weight: 4},
			{SourceNode: kalmanFilter, TargetNode: kalmanFilter, Weight: 6},
			{SourceNode: kalmanFilter, TargetNode: controlLoop, Weight: 6},
			{SourceNode: sensorBus, TargetNode: objectDetector, Weight: 10},
			{SourceNode: objectDetector, TargetNode: controlLoop, Weight: 15},
		},
	}, reducer.DivisibilityGuard())

	// DualDivisibility computes the simultaneous barrier-join hyperperiod when
	// both reduced branches (12 ms and 30 ms) align on a global fusion frame:
	//   Barrier hyperperiod = lcm(12, 30) = 60 ms.
	dual := semiring.DualDivisibility{}
	barrier, _ := reducer.ReduceSemiringToCapturingStates(ctx, dual, reducer.SemiringGraph[uint64]{
		CapturingStates: caps,
		Edges: []reducer.SemiringEdge[uint64]{
			{SourceNode: sensorBus, TargetNode: kalmanFilter, Weight: 12},
			{SourceNode: kalmanFilter, TargetNode: controlLoop, Weight: dual.One()},
			{SourceNode: sensorBus, TargetNode: objectDetector, Weight: 30},
			{SourceNode: objectDetector, TargetNode: controlLoop, Weight: dual.One()},
		},
	}, reducer.DualDivisibilityGuard())

	fmt.Printf("base scheduler tick: %d ms\n", res.Values[0][1])
	fmt.Printf("full-sync barrier hyperperiod: %d ms\n", barrier.Values[0][1])
	// Output:
	// base scheduler tick: 6 ms
	// full-sync barrier hyperperiod: 60 ms
}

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

func TestLinearFieldGuard_MUST_reject_singular_and_nonfinite_pivots(t *testing.T) {
	guard := reducer.LinearFieldGuard()

	require.NoError(t, guard.CheckScalar(3, -2.5))
	require.NoError(t, guard.CheckScalar(3, 0.5))
	for _, bad := range []float64{1.0, 1.0 + 1e-14, math.NaN(), math.Inf(1), math.Inf(-1)} {
		err := guard.CheckScalar(3, bad)
		require.Error(t, err)
		var haz *reducer.CycleHazardError
		require.True(t, errors.As(err, &haz))
		require.Equal(t, "linear_field", haz.Domain)
	}

	// 2x2 singular pivot where det(I - D) == 0: p00=0, p11=0, p01=1, p10=1.
	err := guard.CheckPair(3, 4, 0.0, 1.0, 1.0, 0.0)
	require.Error(t, err)
	var singHaz *reducer.CycleHazardError
	require.True(t, errors.As(err, &singHaz))
	require.Equal(t, "linear_field", singHaz.Domain)

	// Catastrophically ill-conditioned block (kappa_F ~ 4e15) MUST be rejected (T-01).
	require.Error(t, guard.CheckPair(3, 4, 1.0-1e8, -1e8, -1e8, 1.0-(1e8+1e-7)))

	// Rescaled well-conditioned block F = 1e-14 * I_2 (kappa_F = 2) MUST pass (scale-invariant T-01).
	require.NoError(t, guard.CheckPair(3, 4, 1.0-1e-14, 0.0, 0.0, 1.0-1e-14))

	// Nonsingular indefinite block with f00 == 0 (p00 == 1, p11 == 0, p01 = p10 = -1, kappa_F = 3) MUST pass.
	require.NoError(t, guard.CheckPair(3, 4, 1.0, -1.0, -1.0, 0.0))

	// Non-finite off-diagonal MUST be rejected.
	require.Error(t, guard.CheckPair(3, 4, 0.0, math.NaN(), 0.5, 0.0))
	require.Error(t, guard.CheckPair(3, 4, 0.0, 0.5, math.Inf(1), 0.0))
	// Well-conditioned negative diagonal (e.g., Fundamental Form I - L where L_ii > 1) MUST pass.
	require.NoError(t, guard.CheckPair(3, 4, -3.0, 1.0, 1.0, -3.0))
}

func TestDualGuards_MUST_enforce_base_specific_derivative_domains(t *testing.T) {
	t.Run("DualSumProductGuard", func(t *testing.T) {
		g := reducer.DualSumProductGuard()
		require.NoError(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 0.4, Derivative: -5.0}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 1.0, Derivative: 0.0}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 0.4, Derivative: math.NaN()}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 0.4, Derivative: math.Inf(1)}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 0.4, Derivative: math.Inf(-1)}))
	})

	t.Run("DualLinearFieldGuard", func(t *testing.T) {
		g := reducer.DualLinearFieldGuard()
		require.NoError(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: -2.0, Derivative: -1.0}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 1.0, Derivative: 0.0}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: -2.0, Derivative: math.Inf(1)}))
	})

	t.Run("DualLogGuard_accepts_negInf_rejects_posInf_and_NaN", func(t *testing.T) {
		g := reducer.DualLogGuard()
		// Log.Zero() == -Inf is a valid Derivative value!
		require.NoError(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: -1.0, Derivative: math.Inf(-1)}))
		require.NoError(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: -1.0, Derivative: -2.5}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: -1.0, Derivative: math.Inf(1)}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: -1.0, Derivative: math.NaN()}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 0.0, Derivative: -1.0}))
	})

	t.Run("DualTropicalMinPlusGuard_accepts_posInf_rejects_negInf_and_NaN", func(t *testing.T) {
		g := reducer.DualTropicalMinPlusGuard()
		// TropicalMinPlus.Zero() == +Inf and negative 1-upgrades are valid Derivative values!
		require.NoError(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 2.0, Derivative: math.Inf(1)}))
		require.NoError(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 2.0, Derivative: -3.0}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 2.0, Derivative: math.Inf(-1)}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: 2.0, Derivative: math.NaN()}))
		require.Error(t, g.CheckScalar(3, semiring.DualValue[float64]{Primary: -0.5, Derivative: 1.0}))
	})

	t.Run("DualGuard_with_nil_checkDerivative_works_for_Boolean", func(t *testing.T) {
		g := reducer.DualGuard(reducer.SemiringGuard[bool]{}, nil)
		require.NoError(t, g.CheckScalar(3, semiring.DualValue[bool]{Primary: true, Derivative: false}))
		require.NoError(t, g.CheckPair(3, 4,
			semiring.DualValue[bool]{Primary: true, Derivative: false},
			semiring.DualValue[bool]{Primary: true, Derivative: true},
			semiring.DualValue[bool]{Primary: false, Derivative: false},
			semiring.DualValue[bool]{Primary: true, Derivative: false},
		))
	})

	t.Run("VectorDual4SumProductGuard", func(t *testing.T) {
		g := reducer.VectorDual4SumProductGuard()
		okVal := semiring.VectorDual4Value[float64]{Primary: 0.2, Derivatives: [4]float64{1, -2, 3, 0}}
		badVal := semiring.VectorDual4Value[float64]{Primary: 0.2, Derivatives: [4]float64{1, math.NaN(), 3, 0}}
		require.NoError(t, g.CheckScalar(3, okVal))
		err := g.CheckScalar(3, badVal)
		require.Error(t, err)
		var haz *reducer.CycleHazardError
		require.True(t, errors.As(err, &haz))
		require.Equal(t, []graph.NodeID{3}, haz.PivotNodes)

		// CheckPair MUST reject non-finite off-diagonal derivative and attach both pivot nodes.
		err = g.CheckPair(3, 4, okVal, badVal, okVal, okVal)
		require.Error(t, err)
		require.True(t, errors.As(err, &haz))
		require.Equal(t, []graph.NodeID{3, 4}, haz.PivotNodes)
	})

	t.Run("SecondOrderExpectationGuard", func(t *testing.T) {
		g := reducer.SecondOrderExpectationGuard()
		okEdge := semiring.NewSecondOrderEdge(0.2, 2.0, 5.0)
		require.NoError(t, g.CheckScalar(3, okEdge))

		// Probability divergence MUST report Domain == "second_order_expectation".
		err := g.CheckScalar(3, semiring.NewSecondOrderEdge(1.0, 2.0, 5.0))
		require.Error(t, err)
		var haz *reducer.CycleHazardError
		require.True(t, errors.As(err, &haz))
		require.Equal(t, "second_order_expectation", haz.Domain)

		// CheckPair probability divergence AND non-finite off-diagonal moment MUST report Domain == "second_order_expectation".
		err = g.CheckPair(3, 4, semiring.NewSecondOrderEdge(0.5, 1, 1), semiring.NewSecondOrderEdge(0.5, 1, 1), semiring.NewSecondOrderEdge(0.5, 1, 1), semiring.NewSecondOrderEdge(0.5, 1, 1))
		require.Error(t, err)
		require.True(t, errors.As(err, &haz))
		require.Equal(t, "second_order_expectation", haz.Domain)

		badMoment := semiring.NewSecondOrderEdge(0.2, math.Inf(1), 1.0)
		err = g.CheckPair(3, 4, okEdge, badMoment, okEdge, okEdge)
		require.Error(t, err)
		require.True(t, errors.As(err, &haz))
		require.Equal(t, "second_order_expectation", haz.Domain)
		require.Equal(t, []graph.NodeID{3, 4}, haz.PivotNodes)
	})
}

func TestDualSumProduct_MUST_match_Expectation_end_to_end(t *testing.T) {
	ctx := context.Background()
	dualRig := semiring.Dual[float64]{Base: semiring.SumProduct{}}

	rapid.Check(t, func(rt *rapid.T) {
		caps := graph.CapturingStates{1, 2}
		var dualEdges []reducer.SemiringEdge[semiring.DualValue[float64]]
		var expEdges []reducer.SemiringEdge[semiring.ExpectationValue]

		for _, u := range []graph.NodeID{1, 2, 3, 4} {
			for _, v := range []graph.NodeID{1, 2, 3, 4} {
				p := rapid.Float64Range(0.0, 0.2).Draw(rt, "p")
				c := rapid.Float64Range(-5.0, 10.0).Draw(rt, "c")
				dualEdges = append(dualEdges, reducer.SemiringEdge[semiring.DualValue[float64]]{
					SourceNode: u, TargetNode: v, Weight: semiring.DualValue[float64]{Primary: p, Derivative: p * c},
				})
				expEdges = append(expEdges, reducer.SemiringEdge[semiring.ExpectationValue]{
					SourceNode: u, TargetNode: v, Weight: semiring.NewExpectationEdge(p, c),
				})
			}
		}

		dualRes, err := reducer.ReduceSemiringToCapturingStates(
			ctx, dualRig, reducer.SemiringGraph[semiring.DualValue[float64]]{CapturingStates: caps, Edges: dualEdges}, reducer.DualSumProductGuard(),
		)
		require.NoError(rt, err)

		expRes, err := reducer.ReduceSemiringToCapturingStates(
			ctx, semiring.Expectation{}, reducer.SemiringGraph[semiring.ExpectationValue]{CapturingStates: caps, Edges: expEdges}, reducer.ExpectationGuard(),
		)
		require.NoError(rt, err)

		for i := range 2 {
			for j := range 2 {
				require.InDelta(rt, expRes.Values[i][j].Probability, dualRes.Values[i][j].Primary, 1e-10)
				require.InDelta(rt, expRes.Values[i][j].WeightedValue, dualRes.Values[i][j].Derivative, 1e-9)
			}
		}
	})
}

func TestVectorDual4_MUST_match_four_independent_Expectation_passes(t *testing.T) {
	ctx := context.Background()
	vecRig := semiring.VectorDual4[float64]{Base: semiring.SumProduct{}}
	vecGuard := reducer.VectorDual4SumProductGuard()

	rapid.Check(t, func(rt *rapid.T) {
		caps := graph.CapturingStates{1, 2}
		subdomains := map[graph.NodeID]graph.SubdomainID{3: "sub-a", 4: "sub-a", 5: "sub-b", 6: "sub-b"}

		var vecEdges []reducer.SemiringEdge[semiring.VectorDual4Value[float64]]
		var expEdges [4][]reducer.SemiringEdge[semiring.ExpectationValue]

		addEdge := func(u, v graph.NodeID) {
			p := rapid.Float64Range(0.0, 0.18).Draw(rt, "p")
			var d [4]float64
			for ch := range 4 {
				val := rapid.Float64Range(-5.0, 15.0).Draw(rt, "val")
				d[ch] = p * val
				expEdges[ch] = append(expEdges[ch], reducer.SemiringEdge[semiring.ExpectationValue]{
					SourceNode: u, TargetNode: v, Weight: semiring.NewExpectationEdge(p, val),
				})
			}
			vecEdges = append(vecEdges, reducer.SemiringEdge[semiring.VectorDual4Value[float64]]{
				SourceNode: u, TargetNode: v, Weight: semiring.VectorDual4Value[float64]{Primary: p, Derivatives: d},
			})
		}

		addEdge(1, 2)
		addEdge(2, 1)
		for _, sub := range [][]graph.NodeID{{3, 4}, {5, 6}} {
			for _, b := range []graph.NodeID{1, 2} {
				for _, y := range sub {
					addEdge(b, y)
					addEdge(y, b)
				}
			}
			for _, y1 := range sub {
				for _, y2 := range sub {
					addEdge(y1, y2)
				}
			}
		}

		vecGraph := reducer.SemiringGraph[semiring.VectorDual4Value[float64]]{
			CapturingStates: caps, Edges: vecEdges, Subdomains: subdomains,
		}
		monoRes, err := reducer.ReduceSemiringToCapturingStates(ctx, vecRig, vecGraph, vecGuard)
		require.NoError(rt, err)

		sgRes, err := reducer.ReduceSemiringAcrossSubdomains(ctx, vecRig, vecGraph, vecGuard)
		require.NoError(rt, err)

		for ch := range 4 {
			expRes, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.Expectation{},
				reducer.SemiringGraph[semiring.ExpectationValue]{CapturingStates: caps, Edges: expEdges[ch]},
				reducer.ExpectationGuard(),
			)
			require.NoError(rt, err)

			for i := range 2 {
				for j := range 2 {
					require.InDelta(rt, expRes.Values[i][j].Probability, monoRes.Values[i][j].Primary, 1e-10)
					require.InDelta(rt, expRes.Values[i][j].WeightedValue, monoRes.Values[i][j].Derivatives[ch], 1e-9)
					require.InDelta(rt, monoRes.Values[i][j].Primary, sgRes.Values[i][j].Primary, 1e-10)
					require.InDelta(rt, monoRes.Values[i][j].Derivatives[ch], sgRes.Values[i][j].Derivatives[ch], 1e-9)
				}
			}
		}
	})
}

func TestDualLinearField_KronSensitivity_MUST_match_analytical_derivative(t *testing.T) {
	// 3-bus SPD resistor network:
	//   Bus 1 (boundary) --[g13]--> Bus 3 (interior) --[g23]--> Bus 2 (boundary)
	//   plus direct Bus 1 --[g12]--> Bus 2 and shunt g30 on Bus 3 so L is strictly SPD.
	//
	// Analytical Kron reduction eliminates Bus 3:
	//   L_red[1,1] = g12 + g13 - g13^2 / (g13 + g23 + g30)
	//   L_red[1,2] = -g12 - (g13 * g23) / (g13 + g23 + g30)
	// Differentiate with respect to g13 (dL/dg13 has +1 at (1,1),(3,3) and -1 at (1,3),(3,1)):
	//   d(L_red[1,2]) / d(g13) = -g23 * (g23 + g30) / (g13 + g23 + g30)^2.
	ctx := context.Background()
	dualField := semiring.Dual[float64]{Base: semiring.LinearField{}}

	rapid.Check(t, func(rt *rapid.T) {
		g12 := rapid.Float64Range(0.5, 5.0).Draw(rt, "g12")
		g13 := rapid.Float64Range(0.5, 5.0).Draw(rt, "g13")
		g23 := rapid.Float64Range(0.5, 5.0).Draw(rt, "g23")
		g30 := rapid.Float64Range(0.5, 5.0).Draw(rt, "g30")

		// Laplacian L and its exact derivative dL/dg13
		L := [3][3]float64{
			{g12 + g13, -g12, -g13},
			{-g12, g12 + g23, -g23},
			{-g13, -g23, g13 + g23 + g30},
		}
		dL := [3][3]float64{
			{1, 0, -1},
			{0, 0, 0},
			{-1, 0, 1},
		}

		// Shift to Fundamental Form: M(ε) = (I - L) + ε(-dL).
		var edges []reducer.SemiringEdge[semiring.DualValue[float64]]
		for i := range 3 {
			for j := range 3 {
				eye := 0.0
				if i == j {
					eye = 1.0
				}
				edges = append(edges, reducer.SemiringEdge[semiring.DualValue[float64]]{
					SourceNode: graph.NodeID(i + 1),
					TargetNode: graph.NodeID(j + 1),
					Weight:     semiring.DualValue[float64]{Primary: eye - L[i][j], Derivative: -dL[i][j]},
				})
			}
		}

		res, err := reducer.ReduceSemiringToCapturingStates(
			ctx,
			dualField,
			reducer.SemiringGraph[semiring.DualValue[float64]]{
				CapturingStates: graph.CapturingStates{1, 2},
				Edges:           edges,
			},
			reducer.DualLinearFieldGuard(),
		)
		require.NoError(rt, err)

		// Recover L_red = I - S.Primary and dL_red/dg13 = -S.Derivative.
		denom := g13 + g23 + g30
		wantL11 := g12 + g13 - (g13*g13)/denom
		wantL12 := -g12 - (g13*g23)/denom
		wantDL12 := -g23 * (g23 + g30) / (denom * denom)

		gotL11 := 1.0 - res.Values[0][0].Primary
		gotL12 := 0.0 - res.Values[0][1].Primary
		gotDL12 := -res.Values[0][1].Derivative

		require.InDelta(rt, wantL11, gotL11, 1e-10)
		require.InDelta(rt, wantL12, gotL12, 1e-10)
		require.InDelta(rt, wantDL12, gotDL12, 1e-10)
	})
}

func TestDualTropicalMinPlus_MandatoryWaypoint_and_OneUpgrade_with_cycles(t *testing.T) {
	ctx := context.Background()
	rig := semiring.Dual[float64]{Base: semiring.TropicalMinPlus{}}
	inf := math.Inf(1)

	// Graph with cycle 3 <-> 4 (positive weights 2 + 2 = 4):
	//   1 -> 2 direct: weight 10 (unmarked)
	//   1 -> 3: weight 3 (unmarked)
	//   3 -> 4: weight 2 (marked / upgradeable to -1!)
	//   4 -> 3: weight 2 (unmarked)
	//   4 -> 2: weight 3 (unmarked)
	// Shortest unmarked path 1 -> 3 -> 4 -> 2 has cost 3 + 2 + 3 = 8.
	// With 1-upgrade on (3 -> 4) from 2 down to -1 (negative derivative!), shortest
	// path using exactly one upgraded traversal has cost 3 + (-1) + 3 = 5.
	edges := []reducer.SemiringEdge[semiring.DualValue[float64]]{
		{SourceNode: 1, TargetNode: 2, Weight: semiring.DualValue[float64]{Primary: 10, Derivative: inf}},
		{SourceNode: 1, TargetNode: 3, Weight: semiring.DualValue[float64]{Primary: 3, Derivative: inf}},
		{SourceNode: 3, TargetNode: 4, Weight: semiring.DualValue[float64]{Primary: 2, Derivative: -1}},
		{SourceNode: 4, TargetNode: 3, Weight: semiring.DualValue[float64]{Primary: 2, Derivative: inf}},
		{SourceNode: 4, TargetNode: 2, Weight: semiring.DualValue[float64]{Primary: 3, Derivative: inf}},
	}

	res, err := reducer.ReduceSemiringToCapturingStates(
		ctx, rig,
		reducer.SemiringGraph[semiring.DualValue[float64]]{CapturingStates: graph.CapturingStates{1, 2}, Edges: edges},
		reducer.DualTropicalMinPlusGuard(),
	)
	require.NoError(t, err)
	require.InDelta(t, 8.0, res.Values[0][1].Primary, 1e-12)
	require.InDelta(t, 5.0, res.Values[0][1].Derivative, 1e-12)
}

func TestDualBoolean_WaypointReachability(t *testing.T) {
	ctx := context.Background()
	rig := semiring.Dual[bool]{Base: semiring.Boolean{}}

	// 1 -> 2 directly (not flagged), 1 -> 3 -> 2 (edge 3->2 is flagged), 2 -> 4 -> 1 (not flagged).
	edges := []reducer.SemiringEdge[semiring.DualValue[bool]]{
		{SourceNode: 1, TargetNode: 2, Weight: semiring.DualValue[bool]{Primary: true, Derivative: false}},
		{SourceNode: 1, TargetNode: 3, Weight: semiring.DualValue[bool]{Primary: true, Derivative: false}},
		{SourceNode: 3, TargetNode: 2, Weight: semiring.DualValue[bool]{Primary: true, Derivative: true}},
		{SourceNode: 2, TargetNode: 4, Weight: semiring.DualValue[bool]{Primary: true, Derivative: false}},
		{SourceNode: 4, TargetNode: 1, Weight: semiring.DualValue[bool]{Primary: true, Derivative: false}},
	}

	res, err := reducer.ReduceSemiringToCapturingStates(
		ctx, rig,
		reducer.SemiringGraph[semiring.DualValue[bool]]{CapturingStates: graph.CapturingStates{1, 2}, Edges: edges},
		reducer.DualGuard(reducer.SemiringGuard[bool]{}, nil),
	)
	require.NoError(t, err)
	// 1 -> 2: reachable AND touches flagged edge (via 1 -> 3 -> 2).
	require.Equal(t, semiring.DualValue[bool]{Primary: true, Derivative: true}, res.Values[0][1])
	// 2 -> 1: reachable (via 2 -> 4 -> 1), and does NOT touch flagged edge without passing through capturing state 1.
	require.Equal(t, semiring.DualValue[bool]{Primary: true, Derivative: false}, res.Values[1][0])
}

func TestSecondOrderExpectation_AgentRetryLoop_Variance_and_ScatterGather(t *testing.T) {
	ctx := context.Background()
	const (
		promptIngress    graph.NodeID = 1
		resolved         graph.NodeID = 2
		escalatedToHuman graph.NodeID = 3
		plannerLLM       graph.NodeID = 4
		toolCall         graph.NodeID = 5
		verifier         graph.NodeID = 6
	)

	// Same agent retry loop as expectation_test.go:
	//   cycle prob q = 0.25, cycle latency c = 350 ms.
	//   First-pass latency to Resolved = 360 ms, plus N ~ Geom(1 - q) retries * 350 ms.
	//   Exact analytical variance: Var(360 + 350*N) = 350^2 * q / (1 - q)^2 = 122500 * 0.25 / 0.5625 = 54444.444...
	edges := []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
		{SourceNode: promptIngress, TargetNode: plannerLLM, Weight: semiring.NewSecondOrderEdge(1.0, 0.0, 0.0)},
		{SourceNode: plannerLLM, TargetNode: toolCall, Weight: semiring.NewSecondOrderEdge(1.0, 100.0, 100.0)},
		{SourceNode: toolCall, TargetNode: verifier, Weight: semiring.NewSecondOrderEdge(1.0, 200.0, 200.0)},
		{SourceNode: verifier, TargetNode: resolved, Weight: semiring.NewSecondOrderEdge(0.60, 60.0, 60.0)},
		{SourceNode: verifier, TargetNode: escalatedToHuman, Weight: semiring.NewSecondOrderEdge(0.15, 70.0, 70.0)},
		{SourceNode: verifier, TargetNode: plannerLLM, Weight: semiring.NewSecondOrderEdge(0.25, 50.0, 50.0)},
	}

	res, err := reducer.ReduceSemiringToCapturingStates(
		ctx,
		semiring.SecondOrderExpectation{},
		reducer.SemiringGraph[semiring.SecondOrderExpectationValue]{
			CapturingStates: graph.CapturingStates{promptIngress, resolved, escalatedToHuman},
			Edges:           edges,
		},
		reducer.SecondOrderExpectationGuard(),
	)
	require.NoError(t, err)

	toResolved := res.Values[0][1]
	wantVar := (350.0 * 350.0) * 0.25 / (0.75 * 0.75)
	require.InDelta(t, 0.80, toResolved.Probability(), 1e-12)
	require.InDelta(t, 360.0+350.0/3.0, toResolved.MeanFirst(), 1e-9)
	require.InDelta(t, wantVar, toResolved.Variance(), 1e-6)

	// Scatter-gather equivalence over two disjoint subdomains.
	rapid.Check(t, func(rt *rapid.T) {
		caps := graph.CapturingStates{1, 2}
		subdomains := map[graph.NodeID]graph.SubdomainID{3: "sub-a", 4: "sub-a", 5: "sub-b", 6: "sub-b"}
		var sgEdges []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]
		addRand := func(u, v graph.NodeID) {
			p := rapid.Float64Range(0.0, 0.15).Draw(rt, "p")
			u1 := rapid.Float64Range(-3.0, 5.0).Draw(rt, "u1")
			u2 := rapid.Float64Range(-3.0, 5.0).Draw(rt, "u2")
			sgEdges = append(sgEdges, reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
				SourceNode: u, TargetNode: v, Weight: semiring.NewSecondOrderEdge(p, u1, u2),
			})
		}
		addRand(1, 2)
		addRand(2, 1)
		for _, sub := range [][]graph.NodeID{{3, 4}, {5, 6}} {
			for _, b := range []graph.NodeID{1, 2} {
				for _, y := range sub {
					addRand(b, y)
					addRand(y, b)
				}
			}
			for _, y1 := range sub {
				for _, y2 := range sub {
					addRand(y1, y2)
				}
			}
		}

		g := reducer.SemiringGraph[semiring.SecondOrderExpectationValue]{
			CapturingStates: caps, Edges: sgEdges, Subdomains: subdomains,
		}
		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.SecondOrderExpectation{}, g, reducer.SecondOrderExpectationGuard())
		require.NoError(rt, err)
		sg, err := reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.SecondOrderExpectation{}, g, reducer.SecondOrderExpectationGuard())
		require.NoError(rt, err)

		for i := range 2 {
			for j := range 2 {
				require.InDelta(rt, mono.Values[i][j].Probability(), sg.Values[i][j].Probability(), 1e-9)
				require.InDelta(rt, mono.Values[i][j].WeightedFirst(), sg.Values[i][j].WeightedFirst(), 1e-8)
				require.InDelta(rt, mono.Values[i][j].WeightedSecond(), sg.Values[i][j].WeightedSecond(), 1e-8)
				require.InDelta(rt, mono.Values[i][j].WeightedCross(), sg.Values[i][j].WeightedCross(), 1e-7)
			}
		}
	})
}

// Example_dualSecondOrderLatencyVariance computes exact absorbing probability,
// mean latency, and latency standard deviation across a cyclic AI agent retry loop
// in a single pass using SecondOrderExpectation (backed by Dual(Dual(SumProduct))).
func Example_dualSecondOrderLatencyVariance() {
	const (
		promptIngress graph.NodeID = 1
		resolved      graph.NodeID = 2
		escalated     graph.NodeID = 3
		plannerLLM    graph.NodeID = 4
		toolCall      graph.NodeID = 5
		verifier      graph.NodeID = 6
	)
	res, err := reducer.ReduceSemiringToCapturingStates(
		context.Background(),
		semiring.SecondOrderExpectation{},
		reducer.SemiringGraph[semiring.SecondOrderExpectationValue]{
			CapturingStates: graph.CapturingStates{promptIngress, resolved, escalated},
			Edges: []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
				{SourceNode: promptIngress, TargetNode: plannerLLM, Weight: semiring.NewSecondOrderEdge(1.0, 0.0, 0.0)},
				{SourceNode: plannerLLM, TargetNode: toolCall, Weight: semiring.NewSecondOrderEdge(1.0, 100.0, 100.0)},
				{SourceNode: toolCall, TargetNode: verifier, Weight: semiring.NewSecondOrderEdge(1.0, 200.0, 200.0)},
				{SourceNode: verifier, TargetNode: resolved, Weight: semiring.NewSecondOrderEdge(0.60, 60.0, 60.0)},
				{SourceNode: verifier, TargetNode: escalated, Weight: semiring.NewSecondOrderEdge(0.15, 70.0, 70.0)},
				{SourceNode: verifier, TargetNode: plannerLLM, Weight: semiring.NewSecondOrderEdge(0.25, 50.0, 50.0)},
			},
		},
		reducer.SecondOrderExpectationGuard(),
	)
	if err != nil {
		panic(err)
	}

	toResolved := res.Values[0][1]
	fmt.Printf("Resolved: P=%.2f, mean=%.1f ms, stddev=%.1f ms\n",
		toResolved.Probability(), toResolved.MeanFirst(), math.Sqrt(toResolved.Variance()))
	// Output:
	// Resolved: P=0.80, mean=476.7 ms, stddev=233.3 ms
}

// Example_dualKronSensitivity computes both the Kron-reduced Laplacian L_red
// and its exact derivative d(L_red)/d(g13) on a 3-bus resistor network in a
// single pass via forward-mode autodiff over Dual(LinearField).
func Example_dualKronSensitivity() {
	g12, g13, g23, g30 := 1.0, 2.0, 2.0, 1.0
	L := [3][3]float64{
		{g12 + g13, -g12, -g13},
		{-g12, g12 + g23, -g23},
		{-g13, -g23, g13 + g23 + g30},
	}
	dL := [3][3]float64{
		{1, 0, -1},
		{0, 0, 0},
		{-1, 0, 1},
	}
	var edges []reducer.SemiringEdge[semiring.DualValue[float64]]
	for i := range 3 {
		for j := range 3 {
			eye := 0.0
			if i == j {
				eye = 1.0
			}
			edges = append(edges, reducer.SemiringEdge[semiring.DualValue[float64]]{
				SourceNode: graph.NodeID(i + 1),
				TargetNode: graph.NodeID(j + 1),
				Weight:     semiring.DualValue[float64]{Primary: eye - L[i][j], Derivative: -dL[i][j]},
			})
		}
	}

	kronAutodiff := semiring.Dual[float64]{Base: semiring.LinearField{}}
	res, err := reducer.ReduceSemiringToCapturingStates(
		context.Background(),
		kronAutodiff,
		reducer.SemiringGraph[semiring.DualValue[float64]]{
			CapturingStates: graph.CapturingStates{1, 2},
			Edges:           edges,
		},
		reducer.DualLinearFieldGuard(),
	)
	if err != nil {
		panic(err)
	}

	// Recover L_red = I - S.Primary and d(L_red)/d(g13) = -S.Derivative.
	fmt.Printf("L_red[1,2]=%.2f, d(L_red[1,2])/d(g13)=%.2f\n",
		-res.Values[0][1].Primary, -res.Values[0][1].Derivative)
	// Output:
	// L_red[1,2]=-1.80, d(L_red[1,2])/d(g13)=-0.24
}

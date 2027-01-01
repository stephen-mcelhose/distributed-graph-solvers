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

// TestExpectation_MUST_match_SumProduct_and_two_pass_sojourn verifies that a single pass
// of ReduceSemiringToCapturingStates over semiring.Expectation produces:
//  1. Absorbing probabilities P identical to SumProduct / StateReducer, AND
//  2. Expected interior sojourn V matching two-pass (I - P_YY)^-1 s_Y within 1e-9.
func TestExpectation_MUST_match_SumProduct_and_two_pass_sojourn(t *testing.T) {
	ctx := context.Background()

	rapid.Check(t, func(rt *rapid.T) {
		m := rapid.IntRange(2, 3).Draw(rt, "m")
		k := rapid.IntRange(1, 5).Draw(rt, "k")
		n := m + k

		caps := make(graph.CapturingStates, m)
		for i := range m {
			caps[i] = graph.NodeID(i + 1)
		}

		// Per-node dwell times: 0 on capturing states so V sums strictly interior sojourn.
		dwell := make([]float64, n)
		for u := m; u < n; u++ {
			dwell[u] = rapid.Float64Range(0.5, 25.0).Draw(rt, "dwell")
		}

		// Build row-stochastic transition matrix from internal states (and sub-stochastic
		// from capturing states) so every interior row sums to 1.0 and leaks to X > 0.
		prob := make([][]float64, n)
		for u := range n {
			prob[u] = make([]float64, n)
			raw := make([]float64, n)
			sum := 0.0
			for v := range n {
				w := rapid.Float64Range(0.05, 1.0).Draw(rt, "w")
				if u >= m && v < m {
					w += 1.0 // guarantee strong absorption into X (rho(P_YY) < 1)
				}
				raw[v] = w
				sum += w
			}
			for v := range n {
				prob[u][v] = raw[v] / sum
			}
		}

		var expEdges []reducer.SemiringEdge[semiring.ExpectationValue]
		var sumProdEdges []reducer.SemiringEdge[float64]
		for u := range n {
			for v := range n {
				p := prob[u][v]
				// Attach target/source interior dwell time to outgoing edge from u.
				expEdges = append(expEdges, reducer.SemiringEdge[semiring.ExpectationValue]{
					SourceNode: graph.NodeID(u + 1),
					TargetNode: graph.NodeID(v + 1),
					Weight:     semiring.NewExpectationEdge(p, dwell[u]),
				})
				sumProdEdges = append(sumProdEdges, reducer.SemiringEdge[float64]{
					SourceNode: graph.NodeID(u + 1),
					TargetNode: graph.NodeID(v + 1),
					Weight:     p,
				})
			}
		}

		expRes, err := reducer.ReduceSemiringToCapturingStates(
			ctx,
			semiring.Expectation{},
			reducer.SemiringGraph[semiring.ExpectationValue]{CapturingStates: caps, Edges: expEdges},
			reducer.ExpectationGuard(),
		)
		require.NoError(rt, err)

		spRes, err := reducer.ReduceSemiringToCapturingStates(
			ctx,
			semiring.SumProduct{},
			reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: sumProdEdges},
			reducer.SumProductGuard(),
		)
		require.NoError(rt, err)

		// 1. Probability channel MUST match SumProduct absorbing probabilities.
		for i := range m {
			for j := range m {
				require.InDelta(rt, spRes.Values[i][j], expRes.Values[i][j].Probability, 1e-10)
			}
		}

		// 2. For each boundary start i, sum_j V[i][j] MUST equal expected interior sojourn:
		//    E[sojourn from i] = sum_{y in Y} P_{i,y} * ((I - P_YY)^-1 * dwell_Y)[y].
		//    Solve (I - P_YY) * t = dwell_Y by Gaussian elimination for exact reference.
		a := make([][]float64, k)
		rhs := make([]float64, k)
		for r := range k {
			a[r] = make([]float64, k)
			rhs[r] = dwell[m+r]
			for c := range k {
				if r == c {
					a[r][c] = 1.0 - prob[m+r][m+c]
				} else {
					a[r][c] = -prob[m+r][m+c]
				}
			}
		}
		sojournY := solveSmallLinearSystem(a, rhs)
		for i := range m {
			wantExpectedSojourn := 0.0
			for r := range k {
				wantExpectedSojourn += prob[i][m+r] * sojournY[r]
			}
			gotExpectedSojourn := 0.0
			for j := range m {
				gotExpectedSojourn += expRes.Values[i][j].WeightedValue
			}
			require.InDelta(rt, wantExpectedSojourn, gotExpectedSojourn, 1e-9, "sojourn mismatch for boundary %d", i)
		}
	})
}

func TestExpectation_ScatterGather_MUST_match_monolithic_reduction(t *testing.T) {
	ctx := context.Background()

	rapid.Check(t, func(rt *rapid.T) {
		caps := graph.CapturingStates{1, 2}
		// Two disjoint subdomains: Y1 = {3, 4} ("sub-a"), Y2 = {5, 6} ("sub-b").
		subdomains := map[graph.NodeID]graph.SubdomainID{
			3: "sub-a", 4: "sub-a",
			5: "sub-b", 6: "sub-b",
		}

		var edges []reducer.SemiringEdge[semiring.ExpectationValue]
		addRand := func(u, v graph.NodeID, maxP float64) {
			p := rapid.Float64Range(0.0, maxP).Draw(rt, "p")
			c := rapid.Float64Range(0.0, 10.0).Draw(rt, "c")
			edges = append(edges, reducer.SemiringEdge[semiring.ExpectationValue]{
				SourceNode: u, TargetNode: v, Weight: semiring.NewExpectationEdge(p, c),
			})
		}
		// Boundary-to-boundary edges
		addRand(1, 2, 0.2)
		addRand(2, 1, 0.2)
		// Subdomain "sub-a" internal + boundary couplings (row sums < 0.7)
		for _, u := range []graph.NodeID{1, 2} {
			for _, v := range []graph.NodeID{3, 4} {
				addRand(u, v, 0.2)
				addRand(v, u, 0.2)
			}
		}
		for _, u := range []graph.NodeID{3, 4} {
			for _, v := range []graph.NodeID{3, 4} {
				addRand(u, v, 0.2)
			}
		}
		// Subdomain "sub-b" internal + boundary couplings
		for _, u := range []graph.NodeID{1, 2} {
			for _, v := range []graph.NodeID{5, 6} {
				addRand(u, v, 0.2)
				addRand(v, u, 0.2)
			}
		}
		for _, u := range []graph.NodeID{5, 6} {
			for _, v := range []graph.NodeID{5, 6} {
				addRand(u, v, 0.2)
			}
		}

		g := reducer.SemiringGraph[semiring.ExpectationValue]{
			CapturingStates: caps,
			Edges:           edges,
			Subdomains:      subdomains,
		}

		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Expectation{}, g, reducer.ExpectationGuard())
		require.NoError(rt, err)

		sg, err := reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.Expectation{}, g, reducer.ExpectationGuard())
		require.NoError(rt, err)

		for i := range 2 {
			for j := range 2 {
				require.InDelta(rt, mono.Values[i][j].Probability, sg.Values[i][j].Probability, 1e-10)
				require.InDelta(rt, mono.Values[i][j].WeightedValue, sg.Values[i][j].WeightedValue, 1e-10)
			}
		}
	})
}

// TestExpectation_AgentRetryLoop_WorkedExample demonstrates the cyclic AI agent retry
// domain story (PromptIngress -> PlannerLLM -> ToolCall -> Verifier -> Resolved/EscalatedToHuman)
// and verifies the reduced single-pass probabilities and conditional mean latencies against
// exact closed-form geometric series.
func TestExpectation_AgentRetryLoop_WorkedExample(t *testing.T) {
	const (
		promptIngress    graph.NodeID = 1
		resolved         graph.NodeID = 2
		escalatedToHuman graph.NodeID = 3
		plannerLLM       graph.NodeID = 4
		toolCall         graph.NodeID = 5
		verifier         graph.NodeID = 6
	)

	// One cycle PlannerLLM -> ToolCall -> Verifier -> PlannerLLM has:
	//   cycle prob q = 0.25, cycle latency = 100 + 200 + 50 = 350 ms.
	// On each Verifier visit:
	//   - 0.60 -> Resolved (first-pass latency 100 + 200 + 60 = 360 ms; +350 ms per prior retry)
	//   - 0.15 -> EscalatedToHuman (first-pass latency 100 + 200 + 70 = 370 ms; +350 ms per prior retry)
	//   - 0.25 -> PlannerLLM (retry loop edge, cost 50 ms)
	// Exact analytical values:
	//   P(Resolved) = 0.60 / (1 - 0.25) = 0.80
	//   P(Escalated) = 0.15 / (1 - 0.25) = 0.20
	//   E[retries] = q / (1 - q) = 0.25 / 0.75 = 1/3
	//   E[latency | Resolved]  = 360 + (1/3)*350 = 476.666666... ms
	//   E[latency | Escalated] = 370 + (1/3)*350 = 486.666666... ms
	edges := []reducer.SemiringEdge[semiring.ExpectationValue]{
		{SourceNode: promptIngress, TargetNode: plannerLLM, Weight: semiring.NewExpectationEdge(1.0, 0.0)},
		{SourceNode: plannerLLM, TargetNode: toolCall, Weight: semiring.NewExpectationEdge(1.0, 100.0)},
		{SourceNode: toolCall, TargetNode: verifier, Weight: semiring.NewExpectationEdge(1.0, 200.0)},
		{SourceNode: verifier, TargetNode: resolved, Weight: semiring.NewExpectationEdge(0.60, 60.0)},
		{SourceNode: verifier, TargetNode: escalatedToHuman, Weight: semiring.NewExpectationEdge(0.15, 70.0)},
		{SourceNode: verifier, TargetNode: plannerLLM, Weight: semiring.NewExpectationEdge(0.25, 50.0)},
	}

	res, err := reducer.ReduceSemiringToCapturingStates(
		context.Background(),
		semiring.Expectation{},
		reducer.SemiringGraph[semiring.ExpectationValue]{
			CapturingStates: graph.CapturingStates{promptIngress, resolved, escalatedToHuman},
			Edges:           edges,
		},
		reducer.ExpectationGuard(),
	)
	require.NoError(t, err)

	// CapturingStates order: [0]=promptIngress, [1]=resolved, [2]=escalatedToHuman.
	toResolved := res.Values[0][1]
	require.InDelta(t, 0.80, toResolved.Probability, 1e-12)
	require.InDelta(t, 360.0+350.0/3.0, toResolved.ConditionalMean(), 1e-9)

	toEscalated := res.Values[0][2]
	require.InDelta(t, 0.20, toEscalated.Probability, 1e-12)
	require.InDelta(t, 370.0+350.0/3.0, toEscalated.ConditionalMean(), 1e-9)
}

// Example_expectationAgentRetryLoop demonstrates single-pass absorbing probability
// and conditional mean latency over a cyclic AI agent verification loop.
func Example_expectationAgentRetryLoop() {
	const (
		promptIngress    graph.NodeID = 1
		resolved         graph.NodeID = 2
		escalatedToHuman graph.NodeID = 3
		plannerLLM       graph.NodeID = 4
		toolCall         graph.NodeID = 5
		verifier         graph.NodeID = 6
	)
	expectedLatency := semiring.Expectation{}
	res, _ := reducer.ReduceSemiringToCapturingStates(
		context.Background(),
		expectedLatency,
		reducer.SemiringGraph[semiring.ExpectationValue]{
			CapturingStates: graph.CapturingStates{promptIngress, resolved, escalatedToHuman},
			Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
				{SourceNode: promptIngress, TargetNode: plannerLLM, Weight: semiring.NewExpectationEdge(1.0, 0.0)},
				{SourceNode: plannerLLM, TargetNode: toolCall, Weight: semiring.NewExpectationEdge(1.0, 100.0)},
				{SourceNode: toolCall, TargetNode: verifier, Weight: semiring.NewExpectationEdge(1.0, 200.0)},
				{SourceNode: verifier, TargetNode: resolved, Weight: semiring.NewExpectationEdge(0.60, 60.0)},
				{SourceNode: verifier, TargetNode: escalatedToHuman, Weight: semiring.NewExpectationEdge(0.15, 70.0)},
				{SourceNode: verifier, TargetNode: plannerLLM, Weight: semiring.NewExpectationEdge(0.25, 50.0)},
			},
		},
		reducer.ExpectationGuard(),
	)

	fmt.Printf("Resolved: P=%.2f, E[latency]=%.1f ms\n", res.Values[0][1].Probability, res.Values[0][1].ConditionalMean())
	fmt.Printf("Escalated: P=%.2f, E[latency]=%.1f ms\n", res.Values[0][2].Probability, res.Values[0][2].ConditionalMean())
	// Output:
	// Resolved: P=0.80, E[latency]=476.7 ms
	// Escalated: P=0.20, E[latency]=486.7 ms
}

func TestExpectationGuard_MUST_reject_divergent_and_nonfinite_pivots(t *testing.T) {
	ctx := context.Background()
	guard := reducer.ExpectationGuard()
	cases := []struct {
		name             string
		val              semiring.ExpectationValue
		expectNonFiniteW bool
	}{
		{"negative Probability", semiring.ExpectationValue{Probability: -0.1, WeightedValue: 0.0}, false},
		{"Probability == 1.0", semiring.ExpectationValue{Probability: 1.0, WeightedValue: 0.0}, false},
		{"Probability > 1.0", semiring.ExpectationValue{Probability: 1.2, WeightedValue: 1.0}, false},
		{"NaN Probability", semiring.ExpectationValue{Probability: math.NaN(), WeightedValue: 0.0}, true},
		{"NaN WeightedValue", semiring.ExpectationValue{Probability: 0.2, WeightedValue: math.NaN()}, true},
		{"+Inf WeightedValue", semiring.ExpectationValue{Probability: 0.2, WeightedValue: math.Inf(1)}, true},
		{"-Inf WeightedValue", semiring.ExpectationValue{Probability: 0.2, WeightedValue: math.Inf(-1)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := guard.CheckScalar(4, tc.val)
			require.Error(t, err)
			var hazErr *reducer.CycleHazardError
			require.True(t, errors.As(err, &hazErr), "expected CycleHazardError, got %v", err)
			require.Equal(t, "expectation", hazErr.Domain)
			if tc.expectNonFiniteW {
				require.True(
					t,
					math.IsNaN(hazErr.CycleWeight) || math.IsInf(hazErr.CycleWeight, 0),
					"expected CycleWeight to report non-finite offending value, got %g",
					hazErr.CycleWeight,
				)
			}
		})
	}

	// Non-finite WeightedValue on off-diagonal p01 MUST report the non-finite WeightedValue, not Probability.
	err := guard.CheckPair(
		4, 5,
		semiring.ExpectationValue{Probability: 0.1, WeightedValue: 1.0},
		semiring.ExpectationValue{Probability: 0.2, WeightedValue: math.Inf(-1)},
		semiring.ExpectationValue{Probability: 0.2, WeightedValue: 1.0},
		semiring.ExpectationValue{Probability: 0.1, WeightedValue: 1.0},
	)
	require.Error(t, err)
	var offDiagErr *reducer.CycleHazardError
	require.True(t, errors.As(err, &offDiagErr))
	require.True(t, math.IsInf(offDiagErr.CycleWeight, -1), "expected -Inf CycleWeight, got %g", offDiagErr.CycleWeight)

	// 2-cycle spectral radius >= 1 (0.5 * 1/(1-0.5) * 1.0 = 1.0)
	err = guard.CheckPair(
		4, 5,
		semiring.ExpectationValue{Probability: 0.0, WeightedValue: 0.0},
		semiring.ExpectationValue{Probability: 0.5, WeightedValue: 1.0},
		semiring.ExpectationValue{Probability: 1.0, WeightedValue: 1.0},
		semiring.ExpectationValue{Probability: 0.5, WeightedValue: 1.0},
	)
	require.Error(t, err)

	// End-to-end guard enforcement through ReduceSemiringToCapturingStates.
	_, err = reducer.ReduceSemiringToCapturingStates(ctx, semiring.Expectation{}, reducer.SemiringGraph[semiring.ExpectationValue]{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
			{SourceNode: 1, TargetNode: 10, Weight: semiring.NewExpectationEdge(1.0, 5.0)},
			{SourceNode: 10, TargetNode: 10, Weight: semiring.ExpectationValue{Probability: 0.2, WeightedValue: math.NaN()}},
			{SourceNode: 10, TargetNode: 2, Weight: semiring.NewExpectationEdge(0.8, 10.0)},
		},
	}, guard)
	require.Error(t, err)
	var e2eErr *reducer.CycleHazardError
	require.True(t, errors.As(err, &e2eErr))
	require.True(t, math.IsNaN(e2eErr.CycleWeight), "expected NaN CycleWeight, got %g", e2eErr.CycleWeight)
}

func solveSmallLinearSystem(a [][]float64, b []float64) []float64 {
	n := len(b)
	aug := make([][]float64, n)
	for i := range n {
		aug[i] = make([]float64, n+1)
		copy(aug[i], a[i])
		aug[i][n] = b[i]
	}
	for col := range n {
		piv := col
		for r := col + 1; r < n; r++ {
			if math.Abs(aug[r][col]) > math.Abs(aug[piv][col]) {
				piv = r
			}
		}
		aug[col], aug[piv] = aug[piv], aug[col]
		div := aug[col][col]
		for c := col; c <= n; c++ {
			aug[col][c] /= div
		}
		for r := range n {
			if r == col {
				continue
			}
			f := aug[r][col]
			for c := col; c <= n; c++ {
				aug[r][c] -= f * aug[col][c]
			}
		}
	}
	out := make([]float64, n)
	for i := range n {
		out[i] = aug[i][n]
	}
	return out
}

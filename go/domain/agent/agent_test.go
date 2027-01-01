package agent_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/agent"
	"github.com/stephen-mcelhose/star-schur/graph"
)

func TestAnalyzeRetryLoop(t *testing.T) {
	t.Run("MUST match closed-form geometric mean and stddev", func(t *testing.T) {
		ctx := t.Context()

		rapid.Check(t, func(rt *rapid.T) {
			retryProb := rapid.Float64Range(0.05, 0.75).Draw(rt, "retry_prob")
			passProb := (1.0 - retryProb) * 0.8
			escalateProb := (1.0 - retryProb) * 0.2

			wf := agent.Workflow{
				BoundaryStates: graph.CapturingStates{1, 2, 3},
				Transitions: []agent.Transition{
					{From: 1, To: 4, Probability: 1.0, LatencyMS: 0},
					{From: 4, To: 5, Probability: 1.0, LatencyMS: 100},
					{From: 5, To: 6, Probability: 1.0, LatencyMS: 200},
					{From: 6, To: 2, Probability: passProb, LatencyMS: 60},
					{From: 6, To: 3, Probability: escalateProb, LatencyMS: 70},
					{From: 6, To: 4, Probability: retryProb, LatencyMS: 50},
				},
			}

			summary, err := agent.AnalyzeRetryLoop(ctx, wf)
			require.NoError(rt, err)

			got, ok := summary.At(1, 2)
			require.True(rt, ok)

			wantProb := passProb / (1.0 - retryProb)
			wantMean := 360.0 + 350.0*(retryProb/(1.0-retryProb))
			wantVar := (350.0 * 350.0) * retryProb / ((1.0 - retryProb) * (1.0 - retryProb))

			require.InDelta(rt, wantProb, got.Probability, 1e-10)
			require.InDelta(rt, wantMean, got.MeanLatencyMS, 1e-7)
			require.InDelta(rt, wantVar, got.VarianceLatencyMS2, 1e-4)
			require.InDelta(rt, math.Sqrt(wantVar), got.StdDevLatencyMS, 1e-6)
		})
	})
}

func TestAnalyzeMultiMetric(t *testing.T) {
	t.Run("MUST compute all four channels in one pass", func(t *testing.T) {
		wf := agent.Workflow{
			BoundaryStates: graph.CapturingStates{1, 2, 3},
			Transitions: []agent.Transition{
				{From: 1, To: 4, Probability: 1.0, LatencyMS: 0, Hops: 1, TokenCost: 0, Surprisal: 0},
				{From: 4, To: 5, Probability: 1.0, LatencyMS: 100, Hops: 1, TokenCost: 0.02, Surprisal: 0},
				{From: 5, To: 6, Probability: 1.0, LatencyMS: 200, Hops: 1, TokenCost: 0.01, Surprisal: 0},
				{From: 6, To: 2, Probability: 0.60, LatencyMS: 60, Hops: 1, TokenCost: 0.01, Surprisal: -math.Log(0.60)},
				{From: 6, To: 3, Probability: 0.15, LatencyMS: 70, Hops: 1, TokenCost: 0.01, Surprisal: -math.Log(0.15)},
				{From: 6, To: 4, Probability: 0.25, LatencyMS: 50, Hops: 1, TokenCost: 0.005, Surprisal: -math.Log(0.25)},
			},
		}

		multi, err := agent.AnalyzeMultiMetric(t.Context(), wf)
		require.NoError(t, err)

		got, ok := multi.At(1, 2)
		require.True(t, ok)
		// E[retries] = 0.25 / 0.75 = 1/3; each retry adds 350ms, 3 hops, $0.035.
		require.InDelta(t, 0.80, got.Probability, 1e-12)
		require.InDelta(t, 360.0+350.0/3.0, got.MeanLatencyMS, 1e-9)
		require.InDelta(t, 5.0, got.MeanHops, 1e-9) // 4 + 3/3 = 5.0
		require.InDelta(t, 0.04+0.035/3.0, got.MeanTokenCost, 1e-9)
		require.Greater(t, got.MeanSurprisal, 0.0)
	})
}

func ExampleAnalyzeRetryLoop() {
	const (
		promptIngress graph.NodeID = 1
		resolved      graph.NodeID = 2
		escalated     graph.NodeID = 3
		plannerLLM    graph.NodeID = 4
		toolCall      graph.NodeID = 5
		verifier      graph.NodeID = 6
	)
	wf := agent.Workflow{
		BoundaryStates: graph.CapturingStates{promptIngress, resolved, escalated},
		Transitions: []agent.Transition{
			{From: promptIngress, To: plannerLLM, Probability: 1.0, LatencyMS: 0},
			{From: plannerLLM, To: toolCall, Probability: 1.0, LatencyMS: 100},
			{From: toolCall, To: verifier, Probability: 1.0, LatencyMS: 200},
			{From: verifier, To: resolved, Probability: 0.60, LatencyMS: 60},
			{From: verifier, To: escalated, Probability: 0.15, LatencyMS: 70},
			{From: verifier, To: plannerLLM, Probability: 0.25, LatencyMS: 50},
		},
	}

	summary, err := agent.AnalyzeRetryLoop(context.Background(), wf)
	if err != nil {
		panic(err)
	}
	res, _ := summary.At(promptIngress, resolved)
	fmt.Printf("Resolved: P=%.2f, mean=%.1f ms, stddev=%.1f ms\n",
		res.Probability, res.MeanLatencyMS, res.StdDevLatencyMS)
	// Output:
	// Resolved: P=0.80, mean=476.7 ms, stddev=233.3 ms
}

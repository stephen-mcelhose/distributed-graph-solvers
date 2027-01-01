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

	t.Run("MUST report zero stats for unreachable boundary pairs", func(t *testing.T) {
		wf := agent.Workflow{
			BoundaryStates: graph.CapturingStates{1, 2},
			Transitions: []agent.Transition{
				{From: 1, To: 3, Probability: 1.0, LatencyMS: 10},
				{From: 3, To: 2, Probability: 1.0, LatencyMS: 20},
			},
		}
		summary, err := agent.AnalyzeRetryLoop(t.Context(), wf)
		require.NoError(t, err)
		got, ok := summary.At(2, 1)
		require.True(t, ok)
		require.Zero(t, got.Probability)
		require.Zero(t, got.MeanLatencyMS)
	})

	t.Run("MUST reject divergent retry loop", func(t *testing.T) {
		wf := agent.Workflow{
			BoundaryStates: graph.CapturingStates{1, 2},
			Transitions: []agent.Transition{
				{From: 1, To: 3, Probability: 1.0, LatencyMS: 10},
				{From: 3, To: 3, Probability: 1.0, LatencyMS: 20},
				{From: 3, To: 2, Probability: 0.5, LatencyMS: 10},
			},
		}
		_, err := agent.AnalyzeRetryLoop(t.Context(), wf)
		require.Error(t, err)
	})

	t.Run("MUST match unzoned reduction when disjoint Subdomains are provided", func(t *testing.T) {
		base := agent.Workflow{
			BoundaryStates: graph.CapturingStates{1, 2},
			Transitions: []agent.Transition{
				{From: 1, To: 3, Probability: 0.6, LatencyMS: 20},
				{From: 3, To: 3, Probability: 0.25, LatencyMS: 40},
				{From: 3, To: 2, Probability: 0.75, LatencyMS: 30},
				{From: 1, To: 4, Probability: 0.4, LatencyMS: 15},
				{From: 4, To: 2, Probability: 1.0, LatencyMS: 25},
			},
		}
		zoned := base
		zoned.Subdomains = map[graph.NodeID]graph.SubdomainID{3: "zoneA", 4: "zoneB"}

		want, err := agent.AnalyzeRetryLoop(t.Context(), base)
		require.NoError(t, err)
		got, err := agent.AnalyzeRetryLoop(t.Context(), zoned)
		require.NoError(t, err)

		w, _ := want.At(1, 2)
		g, _ := got.At(1, 2)
		require.InDelta(t, w.Probability, g.Probability, 1e-10)
		require.InDelta(t, w.MeanLatencyMS, g.MeanLatencyMS, 1e-8)
		require.InDelta(t, w.VarianceLatencyMS2, g.VarianceLatencyMS2, 1e-6)
	})
}

func TestAnalyzeMultiMetric(t *testing.T) {
	t.Run("MUST compute all four channels in one pass", func(t *testing.T) {
		ctx := t.Context()
		rapid.Check(t, func(rt *rapid.T) {
			retryProb := rapid.Float64Range(0.05, 0.70).Draw(rt, "retry_prob")
			passProb := (1.0 - retryProb) * 0.8
			escalateProb := (1.0 - retryProb) * 0.2

			wf := agent.Workflow{
				BoundaryStates: graph.CapturingStates{1, 2, 3},
				Transitions: []agent.Transition{
					{From: 1, To: 4, Probability: 1.0, LatencyMS: 0, Hops: 1, TokenCost: 0, Surprisal: 0},
					{From: 4, To: 5, Probability: 1.0, LatencyMS: 100, Hops: 1, TokenCost: 0.02, Surprisal: 0},
					{From: 5, To: 6, Probability: 1.0, LatencyMS: 200, Hops: 1, TokenCost: 0.01, Surprisal: 0},
					{From: 6, To: 2, Probability: passProb, LatencyMS: 60, Hops: 1, TokenCost: 0.01, Surprisal: -math.Log(passProb)},
					{From: 6, To: 3, Probability: escalateProb, LatencyMS: 70, Hops: 1, TokenCost: 0.01, Surprisal: -math.Log(escalateProb)},
					{From: 6, To: 4, Probability: retryProb, LatencyMS: 50, Hops: 1, TokenCost: 0.005, Surprisal: -math.Log(retryProb)},
				},
			}

			multi, err := agent.AnalyzeMultiMetric(ctx, wf)
			require.NoError(rt, err)

			got, ok := multi.At(1, 2)
			require.True(rt, ok)
			expRetries := retryProb / (1.0 - retryProb)
			require.InDelta(rt, passProb/(1.0-retryProb), got.Probability, 1e-10)
			require.InDelta(rt, 360.0+350.0*expRetries, got.MeanLatencyMS, 1e-7)
			require.InDelta(rt, 4.0+3.0*expRetries, got.MeanHops, 1e-7)
			require.InDelta(rt, 0.04+0.035*expRetries, got.MeanTokenCost, 1e-9)
			require.Greater(rt, got.MeanSurprisal, 0.0)
		})
	})

	t.Run("MUST reject divergent retry loop", func(t *testing.T) {
		wf := agent.Workflow{
			BoundaryStates: graph.CapturingStates{1, 2},
			Transitions: []agent.Transition{
				{From: 1, To: 3, Probability: 1.0, LatencyMS: 10, Hops: 1},
				{From: 3, To: 3, Probability: 1.0, LatencyMS: 20, Hops: 1},
				{From: 3, To: 2, Probability: 0.5, LatencyMS: 10, Hops: 1},
			},
		}
		_, err := agent.AnalyzeMultiMetric(t.Context(), wf)
		require.Error(t, err)
	})

	t.Run("MUST reject non-finite metrics even when Probability is zero", func(t *testing.T) {
		for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			wf := agent.Workflow{
				BoundaryStates: graph.CapturingStates{1, 2},
				Transitions: []agent.Transition{
					{From: 1, To: 3, Probability: 1.0, LatencyMS: 10, Hops: 1},
					{From: 3, To: 2, Probability: 0.0, LatencyMS: bad, Hops: 1},
				},
			}
			_, err := agent.AnalyzeMultiMetric(t.Context(), wf)
			require.Error(t, err, "bad metric %v", bad)
		}
	})

	t.Run("MUST match unzoned reduction when disjoint Subdomains are provided", func(t *testing.T) {
		base := agent.Workflow{
			BoundaryStates: graph.CapturingStates{1, 2},
			Transitions: []agent.Transition{
				{From: 1, To: 3, Probability: 0.6, LatencyMS: 20, Hops: 1, TokenCost: 0.01, Surprisal: 0.2},
				{From: 3, To: 2, Probability: 1.0, LatencyMS: 30, Hops: 1, TokenCost: 0.02, Surprisal: 0.1},
				{From: 1, To: 4, Probability: 0.4, LatencyMS: 15, Hops: 1, TokenCost: 0.005, Surprisal: 0.3},
				{From: 4, To: 2, Probability: 1.0, LatencyMS: 25, Hops: 1, TokenCost: 0.015, Surprisal: 0.1},
			},
		}
		zoned := base
		zoned.Subdomains = map[graph.NodeID]graph.SubdomainID{3: "zoneA", 4: "zoneB"}

		want, err := agent.AnalyzeMultiMetric(t.Context(), base)
		require.NoError(t, err)
		got, err := agent.AnalyzeMultiMetric(t.Context(), zoned)
		require.NoError(t, err)

		w, _ := want.At(1, 2)
		g, _ := got.At(1, 2)
		require.InDelta(t, w.Probability, g.Probability, 1e-10)
		require.InDelta(t, w.MeanLatencyMS, g.MeanLatencyMS, 1e-8)
		require.InDelta(t, w.MeanHops, g.MeanHops, 1e-8)
		require.InDelta(t, w.MeanTokenCost, g.MeanTokenCost, 1e-10)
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

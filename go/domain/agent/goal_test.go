package agent_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/agent"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

// researchPlan: 1=TaskReceived, 2=GoalMet; 3=Search, 4=QuickDraft, 5=Thorough, 6=Verify, 7=CachedAnswer.
// Routes: quick (gain 7, 230 ms), thorough (gain 10, 530 ms), cached (gain 10, 280 ms).
func researchPlan(selfGrade float64, withSelfGrade bool) agent.Plan {
	steps := []agent.PlanStep{
		{From: 1, To: 3, GoalGain: 1, LatencyMS: 50},
		{From: 3, To: 4, GoalGain: 3, LatencyMS: 100},
		{From: 3, To: 5, GoalGain: 6, LatencyMS: 400},
		{From: 3, To: 7, GoalGain: 6, LatencyMS: 150},
		{From: 4, To: 6, GoalGain: 1, LatencyMS: 60},
		{From: 5, To: 6, GoalGain: 1, LatencyMS: 60},
		{From: 7, To: 6, GoalGain: 1, LatencyMS: 60},
		{From: 6, To: 2, GoalGain: 2, LatencyMS: 20},
	}
	if withSelfGrade {
		steps = append(steps, agent.PlanStep{From: 4, To: 4, GoalGain: selfGrade, LatencyMS: 10})
	}
	return agent.Plan{BoundaryStates: graph.CapturingStates{1, 2}, Steps: steps}
}

func TestAnalyzeGoalFitness(t *testing.T) {
	t.Run("MUST maximize goal gain then minimize latency", func(t *testing.T) {
		res, err := agent.AnalyzeGoalFitness(t.Context(), researchPlan(0, false))
		require.NoError(t, err)
		got, ok := res.At(1, 2)
		require.True(t, ok)
		require.True(t, got.Reachable)
		require.Equal(t, 10.0, got.BestGoalGain)
		require.Equal(t, 280.0, got.LatencyMS)
	})

	t.Run("MUST report unreachable pairs", func(t *testing.T) {
		res, err := agent.AnalyzeGoalFitness(t.Context(), researchPlan(0, false))
		require.NoError(t, err)
		back, _ := res.At(2, 1)
		require.False(t, back.Reachable)
		require.Zero(t, back.BestGoalGain)
		require.Zero(t, back.LatencyMS)
	})

	t.Run("MUST reject positive reward-hacking loop", func(t *testing.T) {
		_, err := agent.AnalyzeGoalFitness(t.Context(), researchPlan(2, true))
		_, ok := errors.AsType[*reducer.CycleHazardError](err)
		require.True(t, ok, "expected *reducer.CycleHazardError, got %v", err)
	})

	t.Run("MUST ignore zero and negative gain loops", func(t *testing.T) {
		base, err := agent.AnalyzeGoalFitness(t.Context(), researchPlan(0, false))
		require.NoError(t, err)
		want, _ := base.At(1, 2)
		for _, selfGrade := range []float64{0, -1, -3} {
			res, err := agent.AnalyzeGoalFitness(t.Context(), researchPlan(selfGrade, true))
			require.NoError(t, err, "selfGrade=%v", selfGrade)
			got, _ := res.At(1, 2)
			require.Equal(t, want, got, "selfGrade=%v", selfGrade)
		}
	})

	t.Run("MUST reject invalid inputs", func(t *testing.T) {
		valid := researchPlan(0, false)
		_, err := agent.AnalyzeGoalFitness(nil, valid) //nolint:staticcheck // testing nil ctx rejection
		require.Error(t, err)

		nan := researchPlan(0, false)
		nan.Steps[0].GoalGain = math.NaN()
		_, err = agent.AnalyzeGoalFitness(t.Context(), nan)
		require.Error(t, err)

		neg := researchPlan(0, false)
		neg.Steps[0].LatencyMS = -1
		_, err = agent.AnalyzeGoalFitness(t.Context(), neg)
		require.Error(t, err)
	})

	t.Run("MUST match brute force over parallel routes", func(t *testing.T) {
		ctx := t.Context()
		rapid.Check(t, func(rt *rapid.T) {
			type route struct{ gain, latency float64 }
			n := rapid.IntRange(1, 5).Draw(rt, "routes")
			routes := make([]route, n)
			steps := make([]agent.PlanStep, 0, 2*n)
			bestGain, bestLatency := math.Inf(-1), math.Inf(1)
			for i := range n {
				g1 := float64(rapid.IntRange(-5, 9).Draw(rt, "g1"))
				g2 := float64(rapid.IntRange(-5, 9).Draw(rt, "g2"))
				l1 := float64(rapid.IntRange(0, 50).Draw(rt, "l1"))
				l2 := float64(rapid.IntRange(0, 50).Draw(rt, "l2"))
				routes[i] = route{gain: g1 + g2, latency: l1 + l2}
				mid := graph.NodeID(10 + i)
				steps = append(steps,
					agent.PlanStep{From: 1, To: mid, GoalGain: g1, LatencyMS: l1},
					agent.PlanStep{From: mid, To: 2, GoalGain: g2, LatencyMS: l2},
				)
			}
			for _, r := range routes {
				if r.gain > bestGain || (r.gain == bestGain && r.latency < bestLatency) {
					bestGain, bestLatency = r.gain, r.latency
				}
			}
			res, err := agent.AnalyzeGoalFitness(ctx, agent.Plan{
				BoundaryStates: graph.CapturingStates{1, 2},
				Steps:          steps,
			})
			require.NoError(rt, err)
			got, _ := res.At(1, 2)
			require.Equal(rt, bestGain, got.BestGoalGain)
			require.Equal(rt, bestLatency, got.LatencyMS)
		})
	})
}

func ExampleAnalyzeGoalFitness() {
	res, err := agent.AnalyzeGoalFitness(context.Background(), researchPlan(0, false))
	if err != nil {
		panic(err)
	}
	fit, _ := res.At(1, 2)
	fmt.Printf("best goal gain %.0f in %.0f ms\n", fit.BestGoalGain, fit.LatencyMS)
	// Output: best goal gain 10 in 280 ms
}

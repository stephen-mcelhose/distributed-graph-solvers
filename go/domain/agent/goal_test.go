package agent_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/agent"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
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

func TestAnalyzeGoalFitness_MUSTMaximizeGoalGainThenMinimizeLatency(t *testing.T) {
	res, err := agent.AnalyzeGoalFitness(context.Background(), researchPlan(0, false))
	if err != nil {
		t.Fatalf("AnalyzeGoalFitness failed: %v", err)
	}
	got, ok := res.At(1, 2)
	if !ok || !got.Reachable {
		t.Fatalf("expected reachable pair (1, 2), got %+v ok=%v", got, ok)
	}
	if got.BestGoalGain != 10 || got.LatencyMS != 280 {
		t.Fatalf("got gain=%v latency=%v, want gain=10 latency=280", got.BestGoalGain, got.LatencyMS)
	}
}

func TestAnalyzeGoalFitness_MUSTReportUnreachablePairs(t *testing.T) {
	res, err := agent.AnalyzeGoalFitness(context.Background(), researchPlan(0, false))
	if err != nil {
		t.Fatalf("AnalyzeGoalFitness failed: %v", err)
	}
	back, _ := res.At(2, 1)
	if back.Reachable || back.BestGoalGain != 0 || back.LatencyMS != 0 {
		t.Fatalf("expected unreachable zero value for GoalMet -> TaskReceived, got %+v", back)
	}
}

func TestAnalyzeGoalFitness_MUSTRejectPositiveRewardHackingLoop(t *testing.T) {
	_, err := agent.AnalyzeGoalFitness(context.Background(), researchPlan(2, true))
	var hazard *reducer.CycleHazardError
	if !errors.As(err, &hazard) {
		t.Fatalf("expected *reducer.CycleHazardError for positive self-grading loop, got %v", err)
	}
}

func TestAnalyzeGoalFitness_MUSTIgnoreZeroAndNegativeGainLoops(t *testing.T) {
	base, err := agent.AnalyzeGoalFitness(context.Background(), researchPlan(0, false))
	if err != nil {
		t.Fatalf("baseline failed: %v", err)
	}
	want, _ := base.At(1, 2)
	for _, selfGrade := range []float64{0, -1, -3} {
		res, err := agent.AnalyzeGoalFitness(context.Background(), researchPlan(selfGrade, true))
		if err != nil {
			t.Fatalf("selfGrade=%v should be accepted: %v", selfGrade, err)
		}
		if got, _ := res.At(1, 2); got != want {
			t.Fatalf("selfGrade=%v changed result: got %+v, want %+v", selfGrade, got, want)
		}
	}
}

func TestAnalyzeGoalFitness_MUSTRejectInvalidInputs(t *testing.T) {
	valid := researchPlan(0, false)
	if _, err := agent.AnalyzeGoalFitness(nil, valid); err == nil { //nolint:staticcheck // testing nil ctx rejection
		t.Fatal("expected error for nil context")
	}
	nan := researchPlan(0, false)
	nan.Steps[0].GoalGain = math.NaN()
	if _, err := agent.AnalyzeGoalFitness(context.Background(), nan); err == nil {
		t.Fatal("expected error for NaN goal gain")
	}
	neg := researchPlan(0, false)
	neg.Steps[0].LatencyMS = -1
	if _, err := agent.AnalyzeGoalFitness(context.Background(), neg); err == nil {
		t.Fatal("expected error for negative latency")
	}
}

func TestAnalyzeGoalFitness_MUSTMatchBruteForceOverParallelRoutes(t *testing.T) {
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
		res, err := agent.AnalyzeGoalFitness(context.Background(), agent.Plan{
			BoundaryStates: graph.CapturingStates{1, 2},
			Steps:          steps,
		})
		if err != nil {
			rt.Fatalf("AnalyzeGoalFitness failed: %v", err)
		}
		got, _ := res.At(1, 2)
		if got.BestGoalGain != bestGain || got.LatencyMS != bestLatency {
			rt.Fatalf("got %+v, want gain=%v latency=%v (routes=%v)", got, bestGain, bestLatency, routes)
		}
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

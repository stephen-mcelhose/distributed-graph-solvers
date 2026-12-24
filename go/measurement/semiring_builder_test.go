package measurement_test

import (
	"math"
	"testing"

	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func TestBuildSemiringTransitionGraph_Properties(t *testing.T) {
	validWindow := measurement.WindowSpec{
		WindowID:        "w1",
		StreamID:        "s1",
		CapturingStates: graph.CapturingStates{1, 3},
	}

	t.Run("MUST reject invalid WindowSpec, unsupported aggregation, empty events, and negative or non-finite weights", func(t *testing.T) {
		ev := []measurement.TransitionEvent{{SourceNode: 1, TargetNode: 2, Weight: 5.0}}
		if _, err := measurement.BuildSemiringTransitionGraph(measurement.WindowSpec{}, ev, measurement.AggregateMean); err == nil {
			t.Fatal("expected error for invalid WindowSpec")
		}
		if _, err := measurement.BuildSemiringTransitionGraph(validWindow, ev, measurement.EdgeAggregation("median")); err == nil {
			t.Fatal("expected error for unsupported aggregation")
		}
		if _, err := measurement.BuildSemiringTransitionGraph(validWindow, nil, measurement.AggregateSum); err == nil {
			t.Fatal("expected error for empty events")
		}
		for _, badW := range []float64{-1.0, math.NaN(), math.Inf(1)} {
			bad := []measurement.TransitionEvent{{SourceNode: 1, TargetNode: 2, Weight: badW}}
			if _, err := measurement.BuildSemiringTransitionGraph(validWindow, bad, measurement.AggregateSum); err == nil {
				t.Fatalf("expected error for invalid weight %v", badW)
			}
		}
	})

	t.Run("MUST aggregate repeated directed edges per EdgeAggregation and omit unobserved pairs", func(t *testing.T) {
		events := []measurement.TransitionEvent{
			{SourceNode: 1, TargetNode: 2, Weight: 10.0},
			{SourceNode: 1, TargetNode: 2, Weight: 30.0},
			{SourceNode: 2, TargetNode: 3, Weight: 4.0},
		}

		cases := []struct {
			agg     measurement.EdgeAggregation
			want12  float64
			want23  float64
			wantLen int
		}{
			{measurement.AggregateSum, 40.0, 4.0, 2},
			{measurement.AggregateMean, 20.0, 4.0, 2},
			{measurement.AggregateMin, 10.0, 4.0, 2},
			{measurement.AggregateMax, 30.0, 4.0, 2},
		}
		for _, tc := range cases {
			sg, err := measurement.BuildSemiringTransitionGraph(validWindow, events, tc.agg)
			if err != nil {
				t.Fatalf("agg %q: %v", tc.agg, err)
			}
			if len(sg.Edges) != tc.wantLen {
				t.Fatalf("agg %q: got %d edges, want %d (absent edges must be omitted)", tc.agg, len(sg.Edges), tc.wantLen)
			}
			if sg.Edges[0].Weight != tc.want12 || sg.Edges[1].Weight != tc.want23 {
				t.Fatalf("agg %q: got weights (%v, %v), want (%v, %v)", tc.agg, sg.Edges[0].Weight, sg.Edges[1].Weight, tc.want12, tc.want23)
			}
		}
	})
}

func TestSojournProjections_Properties(t *testing.T) {
	t.Run("MUST fold non-negative target sojourn times additively onto incoming edges", func(t *testing.T) {
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}}
		sg, err := measurement.BuildSemiringTransitionGraph(win, []measurement.TransitionEvent{
			{SourceNode: 1, TargetNode: 2, Weight: 5.0},
			{SourceNode: 2, TargetNode: 3, Weight: 7.0},
		}, measurement.AggregateMean)
		if err != nil {
			t.Fatal(err)
		}

		folded, err := measurement.FoldTargetSojourn(sg, map[graph.NodeID]float64{2: 12.0, 3: 3.0})
		if err != nil {
			t.Fatalf("FoldTargetSojourn: %v", err)
		}
		if folded.Edges[0].Weight != 17.0 || folded.Edges[1].Weight != 10.0 {
			t.Fatalf("got folded weights (%v, %v), want (17, 10)", folded.Edges[0].Weight, folded.Edges[1].Weight)
		}
		// Original graph must not be mutated.
		if sg.Edges[0].Weight != 5.0 {
			t.Fatal("FoldTargetSojourn mutated original graph")
		}
	})

	t.Run("MUST reject negative or non-finite sojourn values", func(t *testing.T) {
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1}}
		sg, _ := measurement.BuildSemiringTransitionGraph(win, []measurement.TransitionEvent{
			{SourceNode: 1, TargetNode: 2, Weight: 1.0},
		}, measurement.AggregateSum)
		for _, bad := range []float64{-0.1, math.NaN(), math.Inf(1)} {
			if _, err := measurement.FoldTargetSojourn(sg, map[graph.NodeID]float64{2: bad}); err == nil {
				t.Fatalf("expected error for invalid sojourn %v", bad)
			}
		}
	})

	t.Run("MUST solve (I - P_YY) * t_Y = s_Y for expected interior hitting time and reject trapped interior classes", func(t *testing.T) {
		// Interior node 2 self-loops with p=0.5 and exits to CapturingState 1 with p=0.5.
		// With sojourn s_2 = 10ms, expected total time before hitting 1 is 10 / (1 - 0.5) = 20ms.
		mg := graph.SystemGraph{
			DatasetID:       "sojourn_demo",
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1},
			Edges: []graph.Edge{
				{SourceNode: 2, TargetNode: 2, Weight: 0.5},
				{SourceNode: 2, TargetNode: 1, Weight: 0.5},
			},
		}
		times, err := measurement.ExpectedInteriorSojourn(mg, map[graph.NodeID]float64{2: 10.0})
		if err != nil {
			t.Fatalf("ExpectedInteriorSojourn: %v", err)
		}
		if math.Abs(times[2]-20.0) > 1e-9 {
			t.Fatalf("got expected sojourn %v, want 20.0", times[2])
		}

		// Trapped interior node 2 with p(2->2) = 1.0 must fail as singular.
		trapped := graph.SystemGraph{
			DatasetID:       "trapped",
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1},
			Edges:           []graph.Edge{{SourceNode: 2, TargetNode: 2, Weight: 1.0}},
		}
		if _, err := measurement.ExpectedInteriorSojourn(trapped, map[graph.NodeID]float64{2: 10.0}); err == nil {
			t.Fatal("expected singularity error for trapped interior class")
		}
	})
}

func TestSojournProjections_Invariants(t *testing.T) {
	t.Run("MUST satisfy (I - P_YY) * t_Y == s_Y to numerical tolerance for any sub-stochastic interior chain", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			p22 := rapid.Float64Range(0.0, 0.4).Draw(t, "p22")
			p23 := rapid.Float64Range(0.0, 0.4).Draw(t, "p23")
			p32 := rapid.Float64Range(0.0, 0.4).Draw(t, "p32")
			p33 := rapid.Float64Range(0.0, 0.4).Draw(t, "p33")
			s2 := rapid.Float64Range(0.0, 100.0).Draw(t, "s2")
			s3 := rapid.Float64Range(0.0, 100.0).Draw(t, "s3")

			mg := graph.SystemGraph{
				DatasetID:       "rapid_sojourn",
				OperatorFamily:  graph.OperatorFamilyMarkovTransition,
				CapturingStates: graph.CapturingStates{1},
				Edges: []graph.Edge{
					{SourceNode: 2, TargetNode: 2, Weight: p22},
					{SourceNode: 2, TargetNode: 3, Weight: p23},
					{SourceNode: 2, TargetNode: 1, Weight: 1.0 - p22 - p23},
					{SourceNode: 3, TargetNode: 2, Weight: p32},
					{SourceNode: 3, TargetNode: 3, Weight: p33},
					{SourceNode: 3, TargetNode: 1, Weight: 1.0 - p32 - p33},
				},
			}

			got, err := measurement.ExpectedInteriorSojourn(mg, map[graph.NodeID]float64{2: s2, 3: s3})
			if err != nil {
				t.Fatalf("ExpectedInteriorSojourn: %v", err)
			}
			// Verify linear fixed-point identity: t_2 = s_2 + p22*t_2 + p23*t_3.
			res2 := math.Abs((1-p22)*got[2] - p23*got[3] - s2)
			res3 := math.Abs(-p32*got[2] + (1-p33)*got[3] - s3)
			if res2 > 1e-9 || res3 > 1e-9 {
				t.Fatalf("fixed-point residual too large: res2=%g res3=%g", res2, res3)
			}
		})
	})
}

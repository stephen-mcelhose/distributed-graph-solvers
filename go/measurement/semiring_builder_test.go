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

	t.Run("MUST reject invalid WindowSpec, duplicate CapturingStates, unsupported aggregation, empty events, and negative or non-finite weights", func(t *testing.T) {
		ev := []measurement.TransitionEvent{{SourceNode: 1, TargetNode: 2, Weight: 5.0}}
		if _, err := measurement.BuildSemiringTransitionGraph(measurement.WindowSpec{}, ev, measurement.AggregateMean); err == nil {
			t.Fatal("expected error for invalid WindowSpec")
		}
		dupWin := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 1}}
		if _, err := measurement.BuildSemiringTransitionGraph(dupWin, ev, measurement.AggregateMean); err == nil {
			t.Fatal("expected error for duplicate CapturingStates")
		}
		if _, err := measurement.BuildSemiringTransitionGraph(validWindow, ev, measurement.EdgeAggregation("median")); err == nil {
			t.Fatal("expected error for unsupported aggregation")
		}
		if _, err := measurement.BuildSemiringTransitionGraph(validWindow, nil, measurement.AggregateSum); err == nil {
			t.Fatal("expected error for empty events")
		}
		for _, badW := range []float64{-1.0, math.NaN(), math.Inf(1), math.Inf(-1)} {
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
				t.Fatalf("agg %q: got %d edges, want %d", tc.agg, len(sg.Edges), tc.wantLen)
			}
			if sg.Edges[0].Weight != tc.want12 || sg.Edges[1].Weight != tc.want23 {
				t.Fatalf("agg %q: got (%v, %v), want (%v, %v)", tc.agg, sg.Edges[0].Weight, sg.Edges[1].Weight, tc.want12, tc.want23)
			}
		}
	})
}

func TestBuildSemiringTransitionGraph_Invariants(t *testing.T) {
	t.Run("MUST satisfy min <= mean <= max <= sum for every aggregated edge regardless of event order", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			weights := rapid.SliceOfN(rapid.Float64Range(0.0, 1000.0), 1, 15).Draw(t, "weights")
			events := make([]measurement.TransitionEvent, len(weights))
			for i, w := range weights {
				events[i] = measurement.TransitionEvent{SourceNode: 1, TargetNode: 2, Weight: w}
			}
			win := measurement.WindowSpec{WindowID: "w", StreamID: "s", CapturingStates: graph.CapturingStates{1, 2}}

			gMin, err := measurement.BuildSemiringTransitionGraph(win, events, measurement.AggregateMin)
			if err != nil {
				t.Fatal(err)
			}
			gMean, _ := measurement.BuildSemiringTransitionGraph(win, events, measurement.AggregateMean)
			gMax, _ := measurement.BuildSemiringTransitionGraph(win, events, measurement.AggregateMax)
			gSum, _ := measurement.BuildSemiringTransitionGraph(win, events, measurement.AggregateSum)

			vMin, vMean, vMax, vSum := gMin.Edges[0].Weight, gMean.Edges[0].Weight, gMax.Edges[0].Weight, gSum.Edges[0].Weight
			if !(vMin <= vMean+1e-9 && vMean <= vMax+1e-9 && vMax <= vSum+1e-9) {
				t.Fatalf("violated min<=mean<=max<=sum: %v, %v, %v, %v", vMin, vMean, vMax, vSum)
			}
		})
	})
}

func TestMeanNodeMetric_Properties(t *testing.T) {
	t.Run("MUST reject empty metricName and negative or non-finite values while averaging matching channels", func(t *testing.T) {
		if _, err := measurement.MeanNodeMetric(nil, ""); err == nil {
			t.Fatal("expected error for empty metricName")
		}
		bad := []measurement.NodeMetricEvent{{Node: 1, MetricName: "self_time_ms", Value: -1.0}}
		if _, err := measurement.MeanNodeMetric(bad, "self_time_ms"); err == nil {
			t.Fatal("expected error for negative metric value")
		}
		events := []measurement.NodeMetricEvent{
			{Node: 1, MetricName: "self_time_ms", Value: 10.0},
			{Node: 1, MetricName: "self_time_ms", Value: 20.0},
			{Node: 1, MetricName: "other", Value: 999.0},
		}
		means, err := measurement.MeanNodeMetric(events, "self_time_ms")
		if err != nil || math.Abs(means[1]-15.0) > 1e-12 {
			t.Fatalf("MeanNodeMetric = (%v, %v), want 15.0", means, err)
		}
	})
}

func TestFoldTargetDwellTime_Properties(t *testing.T) {
	t.Run("MUST fold non-negative target sojourn times additively onto incoming edges without mutating input", func(t *testing.T) {
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}}
		sg, err := measurement.BuildSemiringTransitionGraph(win, []measurement.TransitionEvent{
			{SourceNode: 1, TargetNode: 2, Weight: 5.0},
			{SourceNode: 2, TargetNode: 3, Weight: 7.0},
		}, measurement.AggregateMean)
		if err != nil {
			t.Fatal(err)
		}

		folded, err := measurement.FoldTargetDwellTime(sg, map[graph.NodeID]float64{2: 12.0, 3: 3.0})
		if err != nil {
			t.Fatalf("FoldTargetDwellTime: %v", err)
		}
		if folded.Edges[0].Weight != 17.0 || folded.Edges[1].Weight != 10.0 {
			t.Fatalf("got folded weights (%v, %v), want (17, 10)", folded.Edges[0].Weight, folded.Edges[1].Weight)
		}
		if sg.Edges[0].Weight != 5.0 {
			t.Fatal("FoldTargetDwellTime mutated original graph")
		}
	})

	t.Run("MUST reject negative or non-finite sojourn values and invalid CapturingStates", func(t *testing.T) {
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1}}
		sg, _ := measurement.BuildSemiringTransitionGraph(win, []measurement.TransitionEvent{
			{SourceNode: 1, TargetNode: 2, Weight: 1.0},
		}, measurement.AggregateSum)
		for _, bad := range []float64{-0.1, math.NaN(), math.Inf(1)} {
			if _, err := measurement.FoldTargetDwellTime(sg, map[graph.NodeID]float64{2: bad}); err == nil {
				t.Fatalf("expected error for invalid sojourn %v", bad)
			}
		}
		sg.CapturingStates = graph.CapturingStates{1, 1}
		if _, err := measurement.FoldTargetDwellTime(sg, nil); err == nil {
			t.Fatal("expected error for duplicate CapturingStates")
		}
	})
}

func TestExpectedInteriorDwellTime_Properties(t *testing.T) {
	t.Run("MUST solve (I - P_YY) * t_Y = s_Y for expected interior hitting time", func(t *testing.T) {
		mg := graph.SystemGraph{
			DatasetID:       "sojourn_demo",
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1},
			Edges: []graph.Edge{
				{SourceNode: 2, TargetNode: 2, Weight: 0.5},
				{SourceNode: 2, TargetNode: 1, Weight: 0.5},
			},
		}
		times, err := measurement.ExpectedInteriorDwellTime(mg, map[graph.NodeID]float64{2: 10.0})
		if err != nil {
			t.Fatalf("ExpectedInteriorDwellTime: %v", err)
		}
		if math.Abs(times[2]-20.0) > 1e-9 {
			t.Fatalf("got expected sojourn %v, want 20.0", times[2])
		}
	})

	t.Run("MUST reject trapped interior classes and non-sub-stochastic interior rows with sum > 1", func(t *testing.T) {
		trapped := graph.SystemGraph{
			DatasetID:       "trapped",
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1},
			Edges:           []graph.Edge{{SourceNode: 2, TargetNode: 2, Weight: 1.0}},
		}
		if _, err := measurement.ExpectedInteriorDwellTime(trapped, map[graph.NodeID]float64{2: 10.0}); err == nil {
			t.Fatal("expected singularity error for trapped interior class")
		}

		// Row sums = 1.6 > 1.0 would produce negative hitting times if not rejected.
		superStochastic := graph.SystemGraph{
			DatasetID:       "super_stochastic",
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1},
			Edges: []graph.Edge{
				{SourceNode: 2, TargetNode: 2, Weight: 0.8},
				{SourceNode: 2, TargetNode: 3, Weight: 0.8},
				{SourceNode: 3, TargetNode: 2, Weight: 0.8},
				{SourceNode: 3, TargetNode: 3, Weight: 0.8},
			},
		}
		if _, err := measurement.ExpectedInteriorDwellTime(superStochastic, map[graph.NodeID]float64{2: 10, 3: 10}); err == nil {
			t.Fatal("expected error for interior row sum > 1.0")
		}
	})
}

func TestExpectedInteriorDwellTime_Invariants(t *testing.T) {
	t.Run("MUST satisfy (I - P_YY) * t_Y == s_Y and t_Y >= s_Y >= 0 for any sub-stochastic interior chain", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			p22 := rapid.Float64Range(0.0, 0.45).Draw(t, "p22")
			p23 := rapid.Float64Range(0.0, 0.45).Draw(t, "p23")
			p32 := rapid.Float64Range(0.0, 0.45).Draw(t, "p32")
			p33 := rapid.Float64Range(0.0, 0.45).Draw(t, "p33")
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

			got, err := measurement.ExpectedInteriorDwellTime(mg, map[graph.NodeID]float64{2: s2, 3: s3})
			if err != nil {
				t.Fatalf("ExpectedInteriorDwellTime: %v", err)
			}
			if got[2] < s2-1e-9 || got[3] < s3-1e-9 {
				t.Fatalf("expected hitting time cannot be less than single-step sojourn: got=%v s=(%v,%v)", got, s2, s3)
			}
			res2 := math.Abs((1-p22)*got[2] - p23*got[3] - s2)
			res3 := math.Abs(-p32*got[2] + (1-p33)*got[3] - s3)
			if res2 > 1e-9 || res3 > 1e-9 {
				t.Fatalf("fixed-point residual too large: res2=%g res3=%g", res2, res3)
			}
		})
	})
}

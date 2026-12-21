package measurement

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

func TestBuildMarkovTransitionGraph(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	type testCase struct {
		name           string
		window         WindowSpec
		events         []TransitionEvent
		wantErrSubstr  string
		wantEdgeCount  int
		wantEdgeWeight map[nodePair]float64
	}

	testCases := []testCase{
		{
			name: "MUST error when CapturingStates is empty",
			window: WindowSpec{
				WindowID: "win-empty-cap",
				StreamID: "mesh",
			},
			events: []TransitionEvent{
				{StreamID: "mesh", ObservedAt: t0, SourceNode: 1, TargetNode: 2, Weight: 1},
			},
			wantErrSubstr: "capturing states",
		},
		{
			name: "MUST error when events slice is empty",
			window: WindowSpec{
				WindowID:        "win-empty-events",
				StreamID:        "mesh",
				CapturingStates: graph.CapturingStates{1, 2},
			},
			events:        nil,
			wantErrSubstr: "events",
		},
		{
			name: "MUST error when any transition weight is NaN",
			window: WindowSpec{
				WindowID:        "win-nan",
				StreamID:        "mesh",
				CapturingStates: graph.CapturingStates{1, 2},
			},
			events: []TransitionEvent{
				{StreamID: "mesh", ObservedAt: t0, SourceNode: 1, TargetNode: 2, Weight: math.NaN()},
			},
			wantErrSubstr: "finite",
		},
		{
			name: "MUST error when any transition weight is negative",
			window: WindowSpec{
				WindowID:        "win-neg",
				StreamID:        "mesh",
				CapturingStates: graph.CapturingStates{1, 2},
			},
			events: []TransitionEvent{
				{StreamID: "mesh", ObservedAt: t0, SourceNode: 1, TargetNode: 2, Weight: -1.0},
			},
			wantErrSubstr: "negative",
		},
		{
			name: "MUST normalize directed counts into row-stochastic probabilities",
			window: WindowSpec{
				WindowID:        "win-mesh",
				StreamID:        "mesh",
				CapturingStates: graph.CapturingStates{10, 20},
			},
			events: []TransitionEvent{
				{StreamID: "mesh", ObservedAt: t0, SourceNode: 10, TargetNode: 30, Weight: 80},
				{StreamID: "mesh", ObservedAt: t0, SourceNode: 10, TargetNode: 20, Weight: 20},
				{StreamID: "mesh", ObservedAt: t0, SourceNode: 20, TargetNode: 10, Weight: 50},
				{StreamID: "mesh", ObservedAt: t0, SourceNode: 20, TargetNode: 30, Weight: 50},
			},
			wantEdgeCount: 4,
			wantEdgeWeight: map[nodePair]float64{
				{source: 10, target: 30}: 0.8,
				{source: 10, target: 20}: 0.2,
				{source: 20, target: 10}: 0.5,
				{source: 20, target: 30}: 0.5,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildMarkovTransitionGraph(tc.window, tc.events)
			if tc.wantErrSubstr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.wantErrSubstr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, graph.OperatorFamilyMarkovTransition, got.OperatorFamily)
			require.Len(t, got.Edges, tc.wantEdgeCount)

			gotMap := make(map[nodePair]float64, len(got.Edges))
			for _, edge := range got.Edges {
				gotMap[nodePair{source: edge.SourceNode, target: edge.TargetNode}] = edge.Weight
			}
			for pair, wantWeight := range tc.wantEdgeWeight {
				require.InDelta(t, wantWeight, gotMap[pair], 1e-12)
			}
		})
	}
}

func TestDiagnoseMetricWindow(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	type testCase struct {
		name               string
		events             []NodeMetricEvent
		storageMode        graph.StorageMode
		wantErr            bool
		wantNeedsBucketing bool
		wantNeedsRidge     bool
		wantEngine         SolverEngine
	}

	testCases := []testCase{
		{
			name:        "MUST error when events slice is empty",
			events:      nil,
			storageMode: graph.StorageModeDense,
			wantErr:     true,
		},
		{
			name:        "MUST error when storageMode is unknown",
			events:      []NodeMetricEvent{{StreamID: "s", ObservedAt: base, Node: 1, Value: 10}},
			storageMode: "unknown",
			wantErr:     true,
		},
		{
			name:        "MUST error when any metric value is NaN",
			events:      []NodeMetricEvent{{StreamID: "s", ObservedAt: base, Node: 1, Value: math.NaN()}},
			storageMode: graph.StorageModeDense,
			wantErr:     true,
		},
		{
			name: "MUST error when metric events mix multiple StreamIDs",
			events: []NodeMetricEvent{
				{StreamID: "s1", ObservedAt: base, Node: 1, MetricName: "temp", Value: 10},
				{StreamID: "s2", ObservedAt: base, Node: 2, MetricName: "temp", Value: 20},
			},
			storageMode: graph.StorageModeDense,
			wantErr:     true,
		},
		{
			name: "MUST error on duplicate (Node, MetricName, ObservedAt) observation",
			events: []NodeMetricEvent{
				{StreamID: "s", ObservedAt: base, Node: 1, MetricName: "temp", Value: 10},
				{StreamID: "s", ObservedAt: base.In(time.FixedZone("UTC+2", 2*3600)), Node: 1, MetricName: "temp", Value: 11},
			},
			storageMode: graph.StorageModeDense,
			wantErr:     true,
		},
		{
			name: "MUST count distinct (Node, MetricName) channels on the same physical node",
			events: []NodeMetricEvent{
				{StreamID: "s", ObservedAt: base, Node: 1, MetricName: "temp", Value: 75.0},
				{StreamID: "s", ObservedAt: base, Node: 1, MetricName: "level", Value: 0.8},
				{StreamID: "s", ObservedAt: base, Node: 1, MetricName: "feed", Value: 500.0},
				{StreamID: "s", ObservedAt: base.Add(time.Minute), Node: 1, MetricName: "temp", Value: 74.0},
				{StreamID: "s", ObservedAt: base.Add(time.Minute), Node: 1, MetricName: "level", Value: 0.8},
				{StreamID: "s", ObservedAt: base.Add(time.Minute), Node: 1, MetricName: "feed", Value: 500.0},
			},
			storageMode:        graph.StorageModeDense,
			wantNeedsBucketing: false,
			wantNeedsRidge:     true, // 2 complete samples <= 3 distinct (Node, MetricName) channels
			wantEngine:         SolverEngineSQLiteInDB,
		},
		{
			name: "MUST flag ragged asynchronous timestamps for time bucketing",
			events: []NodeMetricEvent{
				{StreamID: "s", ObservedAt: base.Add(1 * time.Millisecond), Node: 1, Value: 10},
				{StreamID: "s", ObservedAt: base.Add(3 * time.Millisecond), Node: 2, Value: 12},
				{StreamID: "s", ObservedAt: base.Add(7 * time.Millisecond), Node: 1, Value: 11},
				{StreamID: "s", ObservedAt: base.Add(9 * time.Millisecond), Node: 2, Value: 13},
			},
			storageMode:        graph.StorageModeDense,
			wantNeedsBucketing: true,
			wantNeedsRidge:     true,
			wantEngine:         SolverEngineSQLiteInDB,
		},
		{
			name: "MUST flag short complete window (samples <= nodes) for Ridge shrinkage",
			events: []NodeMetricEvent{
				{StreamID: "s", ObservedAt: base, Node: 1, Value: 10},
				{StreamID: "s", ObservedAt: base, Node: 2, Value: 20},
				{StreamID: "s", ObservedAt: base, Node: 3, Value: 30},
				{StreamID: "s", ObservedAt: base.Add(10 * time.Millisecond), Node: 1, Value: 11},
				{StreamID: "s", ObservedAt: base.Add(10 * time.Millisecond), Node: 2, Value: 21},
				{StreamID: "s", ObservedAt: base.Add(10 * time.Millisecond), Node: 3, Value: 29},
			},
			storageMode:        graph.StorageModeSparse,
			wantNeedsBucketing: false,
			wantNeedsRidge:     true,
			wantEngine:         SolverEngineSQLiteInDB,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DiagnoseMetricWindow(tc.events, tc.storageMode)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantNeedsBucketing, got.NeedsTimeBucketing)
			require.Equal(t, tc.wantNeedsRidge, got.NeedsRidgeShrinkage)
			require.Equal(t, tc.wantEngine, got.RecommendedEngine)
		})
	}
}

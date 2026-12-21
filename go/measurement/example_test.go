package measurement_test

import (
	"fmt"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func ExampleBuildMarkovTransitionGraph() {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	window := measurement.WindowSpec{
		WindowID:        "rpc_window_1",
		StreamID:        "mesh",
		CapturingStates: graph.CapturingStates{1, 2},
	}
	events := []measurement.TransitionEvent{
		{StreamID: "mesh", ObservedAt: now, SourceNode: 1, TargetNode: 3, Weight: 3},
		{StreamID: "mesh", ObservedAt: now, SourceNode: 1, TargetNode: 2, Weight: 1},
		{StreamID: "mesh", ObservedAt: now, SourceNode: 3, TargetNode: 2, Weight: 2},
	}

	systemGraph, err := measurement.BuildMarkovTransitionGraph(window, events)
	if err != nil {
		panic(err)
	}

	fmt.Printf("family=%s edges=%d\n", systemGraph.OperatorFamily, len(systemGraph.Edges))
	// Output:
	// family=markov_absorbing edges=3
}

func ExampleDiagnoseMetricWindow() {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	events := []measurement.NodeMetricEvent{
		{StreamID: "plant", ObservedAt: t0, Node: 1, MetricName: "temp", Value: 75.0},
		{StreamID: "plant", ObservedAt: t0, Node: 1, MetricName: "level", Value: 0.8},
		{StreamID: "plant", ObservedAt: t0.Add(time.Minute), Node: 1, MetricName: "temp", Value: 74.5},
		{StreamID: "plant", ObservedAt: t0.Add(time.Minute), Node: 1, MetricName: "level", Value: 0.82},
	}

	report, err := measurement.DiagnoseMetricWindow(events, graph.StorageModeDense)
	if err != nil {
		panic(err)
	}

	fmt.Printf("channels=%d needs_ridge=%v engine=%s\n",
		report.NodeCount, report.NeedsRidgeShrinkage, report.RecommendedEngine)
	// Output:
	// channels=2 needs_ridge=true engine=sqlite_in_db
}

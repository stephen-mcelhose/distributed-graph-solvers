package detector_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/detector"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func TestRegimeShiftDetector_CollapseReset(t *testing.T) {
	t.Run("MUST reset lastDominant across likelihood collapse and NOT emit false shift", func(t *testing.T) {
		det, err := detector.NewRegimeShiftDetector(detector.RegimeShiftConfig{
			DetectorID: "det_collapse",
			Hygiene:    detector.HygienePolicy{RequireCleanWindow: false},
		})
		require.NoError(t, err)

		ctx := t.Context()
		caps := graph.CapturingStates{1, 2}

		// Window 1: strongly favors state 1 (baseline dominant = 1).
		w1 := adapter.NormalizedBatch{
			Window: measurement.WindowSpec{WindowID: "w1", StreamID: "s", CapturingStates: caps},
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 1, Weight: 9},
				{SourceNode: 1, TargetNode: 2, Weight: 1},
				{SourceNode: 2, TargetNode: 1, Weight: 9},
				{SourceNode: 2, TargetNode: 2, Weight: 1},
			},
		}
		props, err := det.Evaluate(ctx, w1)
		require.NoError(t, err)
		require.Empty(t, props)

		// Window 2: zero transitions between capturing states -> likelihood collapse (!survived).
		w2 := adapter.NormalizedBatch{
			Window: measurement.WindowSpec{WindowID: "w2", StreamID: "s", CapturingStates: caps},
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 3, TargetNode: 4, Weight: 1},
			},
		}
		props, err = det.Evaluate(ctx, w2)
		require.NoError(t, err)
		require.Empty(t, props)

		// Window 3: favors state 2 -> must re-establish baseline, NOT emit false regime:1->2.
		w3 := adapter.NormalizedBatch{
			Window: measurement.WindowSpec{WindowID: "w3", StreamID: "s", CapturingStates: caps},
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 1, Weight: 1},
				{SourceNode: 1, TargetNode: 2, Weight: 9},
				{SourceNode: 2, TargetNode: 1, Weight: 1},
				{SourceNode: 2, TargetNode: 2, Weight: 9},
			},
		}
		props, err = det.Evaluate(ctx, w3)
		require.NoError(t, err)
		require.Empty(t, props, "post-collapse window must establish fresh baseline without false shift")
	})
}

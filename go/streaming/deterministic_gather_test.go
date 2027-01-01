package streaming_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/streaming"
)

func TestBoundaryCoordinator_DeterministicSortedGather(t *testing.T) {
	t.Run("MUST produce identical Regexp Snapshot regardless of apply order across repeated calls", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 2}
		rig := semiring.Regexp{}
		guard := reducer.SemiringGuard[string]{}

		var baseline string
		for trial := range 30 {
			coord, err := streaming.NewBoundaryCoordinator(rig, caps)
			require.NoError(t, err)

			wA, err := streaming.NewSubdomainWorker("sub-a", rig, guard, caps)
			require.NoError(t, err)
			wB, err := streaming.NewSubdomainWorker("sub-b", rig, guard, caps)
			require.NoError(t, err)

			dA, err := wA.Ingest(ctx,
				streaming.EdgeUpdate[string]{SourceNode: 1, TargetNode: 10, Weight: "a"},
				streaming.EdgeUpdate[string]{SourceNode: 10, TargetNode: 2, Weight: ""},
			)
			require.NoError(t, err)
			dB, err := wB.Ingest(ctx,
				streaming.EdgeUpdate[string]{SourceNode: 1, TargetNode: 20, Weight: "b"},
				streaming.EdgeUpdate[string]{SourceNode: 20, TargetNode: 2, Weight: ""},
			)
			require.NoError(t, err)

			if trial%2 == 0 {
				_, err = coord.ApplyDelta(dA)
				require.NoError(t, err)
				_, err = coord.ApplyDelta(dB)
				require.NoError(t, err)
			} else {
				_, err = coord.ApplyDelta(dB)
				require.NoError(t, err)
				_, err = coord.ApplyDelta(dA)
				require.NoError(t, err)
			}

			snap := coord.Snapshot()
			got := snap.Values[0][1]
			if trial == 0 {
				baseline = got
			}
			require.Equal(t, baseline, got)
		}
	})

	t.Run("MUST gather 3 subdomains with float cancellation deterministically", func(t *testing.T) {
		caps := graph.CapturingStates{1, 2}
		rig := semiring.LinearField{}

		var baseline float64
		for trial := range 30 {
			coord, err := streaming.NewBoundaryCoordinator(rig, caps)
			require.NoError(t, err)

			deltas := []streaming.SubdomainDelta[float64]{
				{SubdomainID: "sub-1", Sequence: 1, BoundaryContribution: [][]float64{{0, 1e16}, {0, 0}}},
				{SubdomainID: "sub-2", Sequence: 1, BoundaryContribution: [][]float64{{0, -1e16}, {0, 0}}},
				{SubdomainID: "sub-3", Sequence: 1, BoundaryContribution: [][]float64{{0, 1.0}, {0, 0}}},
			}
			for _, d := range deltas {
				_, err = coord.ApplyDelta(d)
				require.NoError(t, err)
			}
			got := coord.Snapshot().Values[0][1]
			if trial == 0 {
				baseline = got
			}
			require.Equal(t, baseline, got)
		}
	})
}

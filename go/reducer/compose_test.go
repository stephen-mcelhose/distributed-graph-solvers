package reducer_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
)

func TestSemiringReductionResultToEdges_Properties(t *testing.T) {
	t.Run("MUST reject nil semiring and malformed Values dimensions", func(t *testing.T) {
		res := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{0, 1}, {1, 0}},
		}
		_, err := reducer.SemiringReductionResultToEdges[float64](nil, res)
		require.ErrorContains(t, err, "semiring cannot be nil")

		badRows := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{0, 1}},
		}
		_, err = reducer.SemiringReductionResultToEdges(semiring.TropicalMinPlus{}, badRows)
		require.ErrorContains(t, err, "rows")

		badCols := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{0, 1}, {1}},
		}
		_, err = reducer.SemiringReductionResultToEdges(semiring.TropicalMinPlus{}, badCols)
		require.ErrorContains(t, err, "columns")
	})

	t.Run("MUST skip s.Zero() entries and preserve 0.0 weights and diagonal self-loops in TropicalMinPlus", func(t *testing.T) {
		inf := math.Inf(1)
		res := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{10, 20},
			Values: [][]float64{
				{0.0, inf}, // (10,10)=0.0 is valid zero-cost self-loop; (10,20)=+Inf is s.Zero()
				{3.5, inf},
			},
		}
		edges, err := reducer.SemiringReductionResultToEdges(semiring.TropicalMinPlus{}, res)
		require.NoError(t, err)
		require.Equal(t, []reducer.SemiringEdge[float64]{
			{SourceNode: 10, TargetNode: 10, Weight: 0.0},
			{SourceNode: 20, TargetNode: 10, Weight: 3.5},
		}, edges)
	})
}

func TestMergeSemiringReductions_Properties(t *testing.T) {
	t.Run("MUST reject nil semiring or mismatched regionSubdomains length", func(t *testing.T) {
		_, err := reducer.MergeSemiringReductions[bool](nil, graph.CapturingStates{0}, nil, nil, nil)
		require.ErrorContains(t, err, "semiring cannot be nil")

		subs := []reducer.SemiringReductionResult[bool]{
			{CapturingStates: graph.CapturingStates{10}, Values: [][]bool{{true}}},
		}
		_, err = reducer.MergeSemiringReductions(
			semiring.Boolean{},
			graph.CapturingStates{0},
			subs,
			nil,
			[]graph.SubdomainID{"r0", "r1"},
		)
		require.ErrorContains(t, err, "regionSubdomains length")
	})

	t.Run("MUST tag non-top subsystem nodes with regionSubdomains and preserve direct edges", func(t *testing.T) {
		subs := []reducer.SemiringReductionResult[bool]{
			{CapturingStates: graph.CapturingStates{10, 11}, Values: [][]bool{{true, true}, {false, false}}},
			{CapturingStates: graph.CapturingStates{20}, Values: [][]bool{{true}}},
		}
		direct := []reducer.SemiringEdge[bool]{{SourceNode: 0, TargetNode: 10, Weight: true}}
		merged, err := reducer.MergeSemiringReductions(
			semiring.Boolean{},
			graph.CapturingStates{0, 1},
			subs,
			direct,
			[]graph.SubdomainID{"r0", "r1"},
		)
		require.NoError(t, err)
		require.Equal(t, graph.CapturingStates{0, 1}, merged.CapturingStates)
		require.Equal(t, graph.SubdomainID("r0"), merged.Subdomains[10])
		require.Equal(t, graph.SubdomainID("r0"), merged.Subdomains[11])
		require.Equal(t, graph.SubdomainID("r1"), merged.Subdomains[20])
		require.Len(t, merged.Edges, 4) // 1 direct + 2 from r0 + 1 from r1
	})
}

func TestMustComposeHelpers_Properties(t *testing.T) {
	t.Run("MUST return values on valid inputs and panic on invalid inputs", func(t *testing.T) {
		res := reducer.SemiringReductionResult[bool]{
			CapturingStates: graph.CapturingStates{10},
			Values:          [][]bool{{true}},
		}
		edges := reducer.MustSemiringReductionResultToEdges(semiring.Boolean{}, res)
		require.Len(t, edges, 1)

		sg := reducer.MustSemiringReductionResultToSemiringGraph(semiring.Boolean{}, res, nil)
		require.Len(t, sg.Edges, 1)

		merged := reducer.MustMergeSemiringReductions(
			semiring.Boolean{},
			graph.CapturingStates{0},
			[]reducer.SemiringReductionResult[bool]{res},
			nil,
			[]graph.SubdomainID{"r0"},
		)
		require.Len(t, merged.Edges, 1)

		require.Panics(t, func() {
			reducer.MustSemiringReductionResultToEdges[bool](nil, res)
		})
		require.Panics(t, func() {
			reducer.MustSemiringReductionResultToSemiringGraph[bool](nil, res, nil)
		})
		require.Panics(t, func() {
			reducer.MustMergeSemiringReductions[bool](nil, graph.CapturingStates{0}, nil, nil, nil)
		})
	})
}

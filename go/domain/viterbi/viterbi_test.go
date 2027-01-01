package viterbi_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/viterbi"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestReduceMAPLikelihoods_Properties(t *testing.T) {
	t.Run("MUST reject probabilities outside [0, 1] or NaN at entry", func(t *testing.T) {
		for _, bad := range []float64{-0.1, 1.1, math.NaN(), math.Inf(1)} {
			tr := viterbi.Trellis{
				CheckpointStates: graph.CapturingStates{0, 1},
				Transitions:      []viterbi.Transition{{From: 0, To: 1, Weight: bad}},
			}
			_, err := viterbi.ReduceMAPLikelihoods(t.Context(), tr)
			require.ErrorContains(t, err, "probability must be in [0, 1]")
		}
	})

	t.Run("MUST match unrolled 3-step trellis MAP maximum across arbitrary transition weights", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			// Start=0, End=1 (checkpoints); Day1={10,11}, Day2={20,21} (hidden).
			var p0 [2]float64
			var p12 [2][2]float64
			var pEnd [2]float64
			var transitions []viterbi.Transition
			for i := range 2 {
				p0[i] = rapid.Float64Range(0.0, 1.0).Draw(rt, "p0")
				pEnd[i] = rapid.Float64Range(0.0, 1.0).Draw(rt, "pEnd")
				transitions = append(transitions,
					viterbi.Transition{From: 0, To: graph.NodeID(10 + i), Weight: p0[i]},
					viterbi.Transition{From: graph.NodeID(20 + i), To: 1, Weight: pEnd[i]},
				)
				for j := range 2 {
					p12[i][j] = rapid.Float64Range(0.0, 1.0).Draw(rt, "p12")
					transitions = append(transitions, viterbi.Transition{
						From: graph.NodeID(10 + i), To: graph.NodeID(20 + j), Weight: p12[i][j],
					})
				}
			}

			got, err := viterbi.ReduceMAPLikelihoods(t.Context(), viterbi.Trellis{
				CheckpointStates: graph.CapturingStates{0, 1},
				Transitions:      transitions,
			})
			require.NoError(rt, err)

			var expected float64
			for i := range 2 {
				for j := range 2 {
					expected = max(expected, p0[i]*p12[i][j]*pEnd[j])
				}
			}
			actual, ok := got.At(0, 1)
			require.True(rt, ok)
			require.InDelta(rt, expected, actual, 1e-12)
		})
	})
}

func TestLikelihoodTable_Properties(t *testing.T) {
	t.Run("MUST compute max_i (belief[i] * Values[i][j]) in StepMAP and reject invalid beliefs or malformed tables", func(t *testing.T) {
		tbl := viterbi.LikelihoodTable{
			CheckpointStates: graph.CapturingStates{0, 1},
			Values:           [][]float64{{0.5, 0.2}, {0.1, 0.8}},
		}
		next, err := tbl.StepMAP([]float64{0.6, 0.4})
		require.NoError(t, err)
		require.InDelta(t, 0.30, next[0], 1e-12) // max(0.6*0.5, 0.4*0.1) = 0.30
		require.InDelta(t, 0.32, next[1], 1e-12) // max(0.6*0.2, 0.4*0.8) = 0.32

		_, err = tbl.StepMAP([]float64{1.0})
		require.ErrorContains(t, err, "does not match checkpoint count")

		_, err = tbl.StepMAP([]float64{-0.1, 0.5})
		require.ErrorContains(t, err, "finite and non-negative")

		_, err = tbl.StepMAP([]float64{math.NaN(), 0.5})
		require.ErrorContains(t, err, "finite and non-negative")

		malformed := viterbi.LikelihoodTable{CheckpointStates: graph.CapturingStates{0, 1}}
		_, err = malformed.StepMAP([]float64{0.5, 0.5})
		require.ErrorContains(t, err, "rows")

		_, ok := tbl.At(999, 1)
		require.False(t, ok)
	})

	t.Run("MUST reject NaN, Inf, or negative entries in LikelihoodTable.Values", func(t *testing.T) {
		for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -0.1} {
			badTbl := viterbi.LikelihoodTable{
				CheckpointStates: graph.CapturingStates{0, 1},
				Values:           [][]float64{{bad, 0.5}, {0.2, 0.8}},
			}
			_, err := badTbl.StepMAP([]float64{1.0, 0.5})
			require.Error(t, err, "bad value %v", bad)
		}
	})
}

func TestReduceLogMarginals_Properties(t *testing.T) {
	t.Run("MUST reject positive, NaN, or +Inf log-probabilities at entry", func(t *testing.T) {
		for _, bad := range []float64{0.1, math.NaN(), math.Inf(1)} {
			tr := viterbi.Trellis{
				CheckpointStates: graph.CapturingStates{0, 1},
				Transitions:      []viterbi.Transition{{From: 0, To: 1, Weight: bad}},
			}
			_, err := viterbi.ReduceLogMarginals(t.Context(), tr)
			require.ErrorContains(t, err, "log-probability must be <= 0")
		}
	})

	t.Run("MUST treat -Inf log-probability as absent edge (Log.Zero)", func(t *testing.T) {
		tr := viterbi.Trellis{
			CheckpointStates: graph.CapturingStates{0, 1},
			Transitions: []viterbi.Transition{
				{From: 0, To: 1, Weight: math.Inf(-1)},
			},
		}
		var got viterbi.LogMarginalTable
		var err error
		got, err = viterbi.ReduceLogMarginals(t.Context(), tr)
		require.NoError(t, err)
		val, ok := got.At(0, 1)
		require.True(t, ok)
		require.True(t, math.IsInf(val, -1))
	})

	t.Run("MUST reject divergent zero-log-weight interior cycles with CycleHazardError", func(t *testing.T) {
		var hazErr *reducer.CycleHazardError
		_, err := viterbi.ReduceLogMarginals(t.Context(), viterbi.Trellis{
			CheckpointStates: graph.CapturingStates{0, 1},
			Transitions: []viterbi.Transition{
				{From: 0, To: 10, Weight: -1.0},
				{From: 10, To: 10, Weight: 0.0}, // prob 1.0 self-loop -> divergent
				{From: 10, To: 1, Weight: -1.0},
			},
		})
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, "log", hazErr.Domain)
	})

	t.Run("MUST match unrolled 3-step forward log-marginal across arbitrary log-probabilities", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			var p0 [2]float64
			var p12 [2][2]float64
			var pEnd [2]float64
			var transitions []viterbi.Transition
			for i := range 2 {
				p0[i] = rapid.Float64Range(0.05, 0.9).Draw(rt, "p0")
				pEnd[i] = rapid.Float64Range(0.05, 0.9).Draw(rt, "pEnd")
				transitions = append(transitions,
					viterbi.Transition{From: 0, To: graph.NodeID(10 + i), Weight: math.Log(p0[i])},
					viterbi.Transition{From: graph.NodeID(20 + i), To: 1, Weight: math.Log(pEnd[i])},
				)
				for j := range 2 {
					p12[i][j] = rapid.Float64Range(0.05, 0.9).Draw(rt, "p12")
					transitions = append(transitions, viterbi.Transition{
						From: graph.NodeID(10 + i), To: graph.NodeID(20 + j), Weight: math.Log(p12[i][j]),
					})
				}
			}

			got, err := viterbi.ReduceLogMarginals(t.Context(), viterbi.Trellis{
				CheckpointStates: graph.CapturingStates{0, 1},
				Transitions:      transitions,
			})
			require.NoError(rt, err)

			var totalProb float64
			for i := range 2 {
				for j := range 2 {
					totalProb += p0[i] * p12[i][j] * pEnd[j]
				}
			}
			actualLog, ok := got.At(0, 1)
			require.True(rt, ok)
			require.InDelta(rt, math.Log(totalProb), actualLog, 1e-9)
		})
	})
}

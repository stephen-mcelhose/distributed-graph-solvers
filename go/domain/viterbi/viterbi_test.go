package viterbi_test

import (
	"context"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/viterbi"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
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
			_, err := viterbi.ReduceMAPLikelihoods(context.Background(), tr)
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

			got, err := viterbi.ReduceMAPLikelihoods(context.Background(), viterbi.Trellis{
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

	t.Run("MUST reject mismatched belief length in StepMAP", func(t *testing.T) {
		tbl := viterbi.LikelihoodTable{
			CheckpointStates: graph.CapturingStates{0, 1},
			Values:           [][]float64{{0.5, 0.2}, {0.1, 0.8}},
		}
		_, err := tbl.StepMAP([]float64{1.0})
		require.ErrorContains(t, err, "does not match checkpoint count")
	})
}

func TestReduceLogMarginals_Properties(t *testing.T) {
	t.Run("MUST reject positive or non-finite log-probabilities at entry", func(t *testing.T) {
		for _, bad := range []float64{0.1, math.NaN(), math.Inf(1), math.Inf(-1)} {
			tr := viterbi.Trellis{
				CheckpointStates: graph.CapturingStates{0, 1},
				Transitions:      []viterbi.Transition{{From: 0, To: 1, Weight: bad}},
			}
			_, err := viterbi.ReduceLogMarginals(context.Background(), tr)
			require.ErrorContains(t, err, "log-probability must be finite and <= 0")
		}
	})
}

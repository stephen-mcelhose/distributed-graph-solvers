package kron_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/kron"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
	"github.com/stretchr/testify/require"
)

func TestDomainSolvers(t *testing.T) {
	t.Run("MUST reduce all kron solver aliases", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 2}

		// Fundamental Form M = I - Y for a simple 2-bus path through passive bus 3:
		// M[3,3] = 1 - 2 = -1 -> Star(-1) = 1/(1 - (-1)) = 0.5; B*D*C = (-1)*0.5*(-1) = 0.5.
		for _, solver := range []kron.KronCircuitSolver{
			kron.NewKronCircuitSolver(),
			kron.NewSpringStiffnessSolver(),
			kron.NewDiffusionConductanceSolver(),
		} {
			res, err := solver.Reduce(ctx, kron.KronCircuitGraph{
				CapturingStates: caps,
				Edges: []reducer.SemiringEdge[kron.Admittance]{
					{SourceNode: 1, TargetNode: 3, Weight: 1.0},
					{SourceNode: 3, TargetNode: 3, Weight: -1.0},
					{SourceNode: 3, TargetNode: 2, Weight: 1.0},
				},
			})
			require.NoError(t, err)
			got, _ := res.At(1, 2)
			require.InDelta(t, 0.5, got, 1e-12)
		}

		mRes, err := kron.NewMultiLineSensitivitySolver().Reduce(ctx, kron.MultiLineSensitivityGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.VectorDual4Value[kron.Admittance]]{
				{SourceNode: 1, TargetNode: 3, Weight: semiring.VectorDual4Value[kron.Admittance]{Primary: 1.0, Derivatives: [4]float64{1, 0, 0, 0}}},
				{SourceNode: 3, TargetNode: 3, Weight: semiring.VectorDual4Value[kron.Admittance]{Primary: -1.0}},
				{SourceNode: 3, TargetNode: 2, Weight: semiring.VectorDual4Value[kron.Admittance]{Primary: 1.0}},
			},
		})
		require.NoError(t, err)
		mv, _ := mRes.At(1, 2)
		require.InDelta(t, 0.5, mv.Primary, 1e-12)
		require.InDelta(t, 0.5, mv.Derivatives[0], 1e-12)
	})
}

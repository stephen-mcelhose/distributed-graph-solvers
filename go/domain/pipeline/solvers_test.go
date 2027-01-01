package pipeline_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/pipeline"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
	"github.com/stretchr/testify/require"
)

func TestDomainSolvers(t *testing.T) {
	t.Run("MUST reduce all pipeline solver aliases", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 3}

		for _, solver := range []pipeline.SLADwellSolver{
			pipeline.NewSLADwellSolver(),
			pipeline.NewPipelineCostSolver(),
			pipeline.NewRetryAmplificationSolver(),
		} {
			res, err := solver.Reduce(ctx, pipeline.SLADwellGraph{
				CapturingStates: caps,
				Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
					{SourceNode: 1, TargetNode: 2, Weight: semiring.NewExpectationEdge(1.0, 10.0)},
					{SourceNode: 2, TargetNode: 3, Weight: semiring.NewExpectationEdge(1.0, 20.0)},
				},
			})
			require.NoError(t, err)
			v, _ := res.At(1, 3)
			require.InDelta(t, 30.0, v.ConditionalMean(), 1e-12)
		}

		varRes, err := pipeline.NewSLAVarianceSolver().Reduce(ctx, pipeline.SLAVarianceGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.NewSecondOrderEdge(1.0, 4.0, 4.0)},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.NewSecondOrderEdge(1.0, 6.0, 6.0)},
			},
		})
		require.NoError(t, err)
		vv, _ := varRes.At(1, 3)
		require.InDelta(t, 10.0, vv.MeanFirst(), 1e-12)

		mmRes, err := pipeline.NewMultiMetricPipelineSolver().Reduce(ctx, pipeline.MultiMetricPipelineGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.VectorDual4Value[float64]]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.VectorDual4Value[float64]{Primary: 1.0, Derivatives: [4]float64{1, 2, 3, 4}}},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.VectorDual4Value[float64]{Primary: 1.0, Derivatives: [4]float64{5, 6, 7, 8}}},
			},
		})
		require.NoError(t, err)
		mmv, _ := mmRes.At(1, 3)
		require.InDelta(t, 6.0, mmv.Derivatives[0], 1e-12)

		bcRes, err := pipeline.NewBestCaseLatencySolver().Reduce(ctx, reducer.Graph[pipeline.Latency]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[pipeline.Latency]{
				{SourceNode: 1, TargetNode: 2, Weight: 3},
				{SourceNode: 2, TargetNode: 3, Weight: 4},
			},
		})
		require.NoError(t, err)
		bc, _ := bcRes.At(1, 3)
		require.InDelta(t, 7.0, bc, 1e-12)

		cpRes, err := pipeline.NewCriticalPathSolver().Reduce(ctx, reducer.Graph[pipeline.Latency]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[pipeline.Latency]{
				{SourceNode: 1, TargetNode: 2, Weight: 5},
				{SourceNode: 2, TargetNode: 3, Weight: 7},
			},
		})
		require.NoError(t, err)
		cp, _ := cpRes.At(1, 3)
		require.InDelta(t, 12.0, cp, 1e-12)

		probRes, err := pipeline.NewCompletionProbabilitySolver().Reduce(ctx, reducer.Graph[pipeline.Probability]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[pipeline.Probability]{
				{SourceNode: 1, TargetNode: 2, Weight: 0.5},
				{SourceNode: 2, TargetNode: 3, Weight: 0.5},
			},
		})
		require.NoError(t, err)
		p, _ := probRes.At(1, 3)
		require.InDelta(t, 0.25, p, 1e-12)

		cptRes, err := pipeline.NewCriticalPathTraceSolver().Reduce(ctx, reducer.Graph[semiring.Tuple[pipeline.Latency, pipeline.StageTrace]]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.Tuple[pipeline.Latency, pipeline.StageTrace]]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[pipeline.Latency, pipeline.StageTrace]{First: 10, Second: semiring.EncodeShortLexToken(2)}},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.Tuple[pipeline.Latency, pipeline.StageTrace]{First: 15, Second: semiring.EncodeShortLexToken(3)}},
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[pipeline.Latency, pipeline.StageTrace]{First: 12, Second: semiring.EncodeShortLexToken(3)}},
			},
		})
		require.NoError(t, err)
		cpt, _ := cptRes.At(1, 3)
		require.InDelta(t, 25.0, cpt.First, 1e-12)
		cpStages, err := semiring.DecodeShortLexTokens(cpt.Second)
		require.NoError(t, err)
		require.Equal(t, []int64{2, 3}, cpStages)

		bctRes, err := pipeline.NewBestCaseTraceSolver().Reduce(ctx, reducer.Graph[semiring.Tuple[pipeline.Latency, pipeline.StageTrace]]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.Tuple[pipeline.Latency, pipeline.StageTrace]]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[pipeline.Latency, pipeline.StageTrace]{First: 10, Second: semiring.EncodeShortLexToken(2)}},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.Tuple[pipeline.Latency, pipeline.StageTrace]{First: 15, Second: semiring.EncodeShortLexToken(3)}},
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[pipeline.Latency, pipeline.StageTrace]{First: 12, Second: semiring.EncodeShortLexToken(3)}},
			},
		})
		require.NoError(t, err)
		bct, _ := bctRes.At(1, 3)
		require.InDelta(t, 12.0, bct.First, 1e-12)
		bcStages, err := semiring.DecodeShortLexTokens(bct.Second)
		require.NoError(t, err)
		require.Equal(t, []int64{3}, bcStages)

		// Zero-value-safe solvers: LineageSolver, PipelineThroughputSolver, BlastRadiusSolver
		var lineageSolver pipeline.LineageSolver
		linRes, err := lineageSolver.Reduce(ctx, pipeline.LineageGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[pipeline.LineageTag]{
				{SourceNode: 1, TargetNode: 2, Weight: "auth"},
				{SourceNode: 2, TargetNode: 3, Weight: "db"},
			},
		})
		require.NoError(t, err)
		lin, _ := linRes.At(1, 3)
		require.Contains(t, lin, "auth")
		require.Contains(t, lin, "db")

		var throughputSolver pipeline.PipelineThroughputSolver
		tpRes, err := throughputSolver.Reduce(ctx, reducer.Graph[pipeline.Throughput]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[pipeline.Throughput]{
				{SourceNode: 1, TargetNode: 2, Weight: 100},
				{SourceNode: 2, TargetNode: 3, Weight: 40},
			},
		})
		require.NoError(t, err)
		tp, _ := tpRes.At(1, 3)
		require.InDelta(t, 40.0, tp, 1e-12)

		var blastSolver pipeline.BlastRadiusSolver
		brRes, err := blastSolver.Reduce(ctx, reducer.Graph[pipeline.FaultReachable]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[pipeline.FaultReachable]{
				{SourceNode: 1, TargetNode: 2, Weight: true},
				{SourceNode: 2, TargetNode: 3, Weight: true},
			},
		})
		require.NoError(t, err)
		br, _ := brRes.At(1, 3)
		require.True(t, br)
	})
}

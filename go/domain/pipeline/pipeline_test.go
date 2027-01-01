package pipeline_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/pipeline"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func samplePipeline(cacheHit, dbRetry float64) pipeline.Pipeline {
	return pipeline.Pipeline{
		BoundaryStates: graph.CapturingStates{1, 2},
		Steps: []pipeline.ServiceStep{
			{From: 1, To: 3, Probability: 1.0, LatencyMS: 15, LineageTag: "auth"},
			{From: 3, To: 4, Probability: 1.0, LatencyMS: 5, LineageTag: "cache"},
			{From: 4, To: 2, Probability: cacheHit, LatencyMS: 2, LineageTag: "hit"},
			{From: 4, To: 5, Probability: 1.0 - cacheHit, LatencyMS: 10, LineageTag: "miss"},
			{From: 5, To: 5, Probability: dbRetry, LatencyMS: 40, LineageTag: "db_retry"},
			{From: 5, To: 2, Probability: 1.0 - dbRetry, LatencyMS: 30, LineageTag: "db"},
		},
	}
}

func TestAnalyzeSLADwellTime(t *testing.T) {
	t.Run("MUST match closed form across cache and retries", func(t *testing.T) {
		ctx := t.Context()
		rapid.Check(t, func(rt *rapid.T) {
			hit := float64(rapid.IntRange(0, 100).Draw(rt, "hitPct")) / 100.0
			retry := float64(rapid.IntRange(0, 85).Draw(rt, "retryPct")) / 100.0

			res, err := pipeline.AnalyzeSLADwellTime(ctx, samplePipeline(hit, retry))
			require.NoError(rt, err)
			st, ok := res.At(1, 2)
			require.True(rt, ok)
			wantDwell := hit*22.0 + (1.0-hit)*(60.0+40.0*retry/(1.0-retry))
			require.InDelta(rt, 1.0, st.CompletionProbability, 1e-9)
			require.InDelta(rt, wantDwell, st.MeanDwellMS, 1e-7)
		})
	})

	t.Run("MUST reject divergent retry loop", func(t *testing.T) {
		_, err := pipeline.AnalyzeSLADwellTime(t.Context(), samplePipeline(0.5, 1.0))
		require.Error(t, err)
	})
}

func TestTraceDependencyLineage(t *testing.T) {
	t.Run("MUST drop zero-probability branches", func(t *testing.T) {
		full, err := pipeline.TraceDependencyLineage(t.Context(), samplePipeline(0.7, 0.2))
		require.NoError(t, err)
		expr, ok := full.Lineage(1, 2)
		require.True(t, ok)
		for _, tok := range []string{"auth", "cache", "hit", "miss", "db_retry", "db"} {
			require.Contains(t, expr, tok)
		}

		cacheOnly, err := pipeline.TraceDependencyLineage(t.Context(), samplePipeline(1.0, 0.2))
		require.NoError(t, err)
		exprCacheOnly, _ := cacheOnly.Lineage(1, 2)
		require.NotContains(t, exprCacheOnly, "db")
	})
}

func ExampleAnalyzeSLADwellTime() {
	res, err := pipeline.AnalyzeSLADwellTime(context.Background(), samplePipeline(0.7, 0.2))
	if err != nil {
		panic(err)
	}
	st, _ := res.At(1, 2)
	fmt.Printf("Mean SLA Dwell: %.1f ms (P=%.0f%%)\n", st.MeanDwellMS, st.CompletionProbability*100)
	// Output: Mean SLA Dwell: 36.4 ms (P=100%)
}

func ExampleTraceDependencyLineage() {
	res, err := pipeline.TraceDependencyLineage(context.Background(), samplePipeline(1.0, 0.2))
	if err != nil {
		panic(err)
	}
	expr, _ := res.Lineage(1, 2)
	fmt.Println(expr)
	// Output: (auth · (cache · hit))
}

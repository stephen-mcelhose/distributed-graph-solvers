package pipeline_test

import (
	"context"
	"fmt"
	"math"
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

	t.Run("MUST reject invalid inputs at boundary", func(t *testing.T) {
		_, err := pipeline.AnalyzeSLADwellTime(nil, samplePipeline(0.5, 0.2)) //nolint:staticcheck // testing nil ctx
		require.Error(t, err)

		for _, badProb := range []float64{-0.1, 1.5, math.NaN(), math.Inf(1)} {
			p := samplePipeline(0.5, 0.2)
			p.Steps[0].Probability = badProb
			_, err = pipeline.AnalyzeSLADwellTime(t.Context(), p)
			require.Error(t, err)
		}
		for _, badLat := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			p := samplePipeline(0.5, 0.2)
			p.Steps[0].LatencyMS = badLat
			_, err = pipeline.AnalyzeSLADwellTime(t.Context(), p)
			require.Error(t, err)
		}
	})

	t.Run("MUST report zero completion probability for unreachable pairs", func(t *testing.T) {
		res, err := pipeline.AnalyzeSLADwellTime(t.Context(), samplePipeline(0.7, 0.2))
		require.NoError(t, err)
		st, ok := res.At(2, 1)
		require.True(t, ok)
		require.Zero(t, st.CompletionProbability)
	})

	t.Run("MUST match unzoned reduction when disjoint Subdomains are provided", func(t *testing.T) {
		base := pipeline.Pipeline{
			BoundaryStates: graph.CapturingStates{1, 2},
			Steps: []pipeline.ServiceStep{
				{From: 1, To: 3, Probability: 0.6, LatencyMS: 10, LineageTag: "a"},
				{From: 3, To: 2, Probability: 1.0, LatencyMS: 20, LineageTag: "b"},
				{From: 1, To: 4, Probability: 0.4, LatencyMS: 15, LineageTag: "c"},
				{From: 4, To: 2, Probability: 1.0, LatencyMS: 25, LineageTag: "d"},
			},
		}
		zoned := base
		zoned.Subdomains = map[graph.NodeID]graph.SubdomainID{3: "zoneA", 4: "zoneB"}

		want, err := pipeline.AnalyzeSLADwellTime(t.Context(), base)
		require.NoError(t, err)
		got, err := pipeline.AnalyzeSLADwellTime(t.Context(), zoned)
		require.NoError(t, err)

		w, _ := want.At(1, 2)
		g, _ := got.At(1, 2)
		require.InDelta(t, w.CompletionProbability, g.CompletionProbability, 1e-10)
		require.InDelta(t, w.MeanDwellMS, g.MeanDwellMS, 1e-8)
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

	t.Run("MUST reject invalid inputs and reserved lineage tags", func(t *testing.T) {
		_, err := pipeline.TraceDependencyLineage(nil, samplePipeline(0.7, 0.2)) //nolint:staticcheck // testing nil ctx
		require.Error(t, err)

		for _, badTag := range []string{"", "0", "1"} {
			p := samplePipeline(0.7, 0.2)
			p.Steps[0].LineageTag = badTag
			_, err = pipeline.TraceDependencyLineage(t.Context(), p)
			require.Error(t, err)
		}
		overProb := samplePipeline(0.7, 0.2)
		overProb.Steps[0].Probability = 1.5
		_, err = pipeline.TraceDependencyLineage(t.Context(), overProb)
		require.Error(t, err)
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

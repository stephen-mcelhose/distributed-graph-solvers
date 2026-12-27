package pipeline_test

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/pipeline"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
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

func TestAnalyzeSLADwellTime_MUSTMatchClosedFormAcrossCacheAndRetries(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		hit := float64(rapid.IntRange(0, 100).Draw(rt, "hitPct")) / 100.0
		retry := float64(rapid.IntRange(0, 85).Draw(rt, "retryPct")) / 100.0

		res, err := pipeline.AnalyzeSLADwellTime(context.Background(), samplePipeline(hit, retry))
		if err != nil {
			rt.Fatalf("AnalyzeSLADwellTime failed: %v", err)
		}
		st, ok := res.At(1, 2)
		if !ok {
			rt.Fatal("missing boundary pair (1, 2)")
		}
		wantDwell := hit*22.0 + (1.0-hit)*(60.0+40.0*retry/(1.0-retry))
		if math.Abs(st.CompletionProbability-1.0) > 1e-9 {
			rt.Fatalf("CompletionProbability = %v, want 1.0", st.CompletionProbability)
		}
		if math.Abs(st.MeanDwellMS-wantDwell) > 1e-7 {
			rt.Fatalf("MeanDwellMS = %v, want %v", st.MeanDwellMS, wantDwell)
		}
	})
}

func TestAnalyzeSLADwellTime_MUSTRejectDivergentRetryLoop(t *testing.T) {
	if _, err := pipeline.AnalyzeSLADwellTime(context.Background(), samplePipeline(0.5, 1.0)); err == nil {
		t.Fatal("expected ExpectationGuard error when dbRetry == 1.0")
	}
}

func TestTraceDependencyLineage_MUSTDropZeroProbabilityBranches(t *testing.T) {
	full, err := pipeline.TraceDependencyLineage(context.Background(), samplePipeline(0.7, 0.2))
	if err != nil {
		t.Fatalf("TraceDependencyLineage failed: %v", err)
	}
	expr, ok := full.Lineage(1, 2)
	if !ok {
		t.Fatal("missing lineage for (1, 2)")
	}
	for _, tok := range []string{"auth", "cache", "hit", "miss", "db_retry", "db"} {
		if !strings.Contains(expr, tok) {
			t.Fatalf("expected token %q in lineage %q", tok, expr)
		}
	}

	cacheOnly, err := pipeline.TraceDependencyLineage(context.Background(), samplePipeline(1.0, 0.2))
	if err != nil {
		t.Fatalf("TraceDependencyLineage (cache-only) failed: %v", err)
	}
	exprCacheOnly, _ := cacheOnly.Lineage(1, 2)
	if strings.Contains(exprCacheOnly, "db") {
		t.Fatalf("expected DB to vanish at 100%% cache hit, got %q", exprCacheOnly)
	}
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

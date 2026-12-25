package sqliteadapter

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

var benchmarkOperatorSink graph.BoundaryOperator

func resolveSeededDatabasePath() string {
	if configured := os.Getenv("DGS_DB_PATH"); configured != "" {
		return configured
	}
	return filepath.Join("..", "..", "..", "data", "dgs.db")
}

// BenchmarkReduceSeededDatasets benchmarks Go StateReducer across every dataset
// seeded by benchmarks/seed_db.py, reporting both full SQLite-read + reduction
// (DBReadAndReduce) and pure in-memory reduction (PureReduce).
func BenchmarkReduceSeededDatasets(b *testing.B) {
	databasePath := resolveSeededDatabasePath()
	if _, err := os.Stat(databasePath); os.IsNotExist(err) {
		b.Skipf("seeded database %s not found; run 'make seed' first", databasePath)
	}

	ctx := b.Context()
	repo, err := Open(ctx, databasePath)
	require.NoError(b, err)
	defer func() {
		_ = repo.Close()
	}()

	summaries, err := repo.ListDatasets(ctx)
	require.NoError(b, err)
	require.NotEmpty(b, summaries)

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	require.NoError(b, err)

	for _, summary := range summaries {
		benchmarkDatasetReduction(b, repo, stateReducer, summary)
	}
}

func benchmarkDatasetReduction(
	b *testing.B,
	repo *Repository,
	stateReducer *reducer.StateReducer,
	summary DatasetSummary,
) {
	b.Helper()
	ctx := b.Context()

	preloadedGraph, err := repo.LoadSystemGraph(ctx, summary.DatasetID)
	require.NoError(b, err)

	// Pre-flight check that reduction succeeds and satisfies domain invariants before timing.
	baseline, err := stateReducer.ReduceToCapturingStates(ctx, preloadedGraph)
	require.NoError(b, err)
	require.Len(b, baseline.Values, summary.CapturingCount)
	assertBenchmarkOperatorSanity(b, preloadedGraph.OperatorFamily, baseline)

	b.Run("DBReadAndReduce/"+summary.DatasetID, func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			systemGraph, loadErr := repo.LoadSystemGraph(ctx, summary.DatasetID)
			if loadErr != nil {
				b.Fatal(loadErr)
			}
			operator, reduceErr := stateReducer.ReduceToCapturingStates(ctx, systemGraph)
			if reduceErr != nil {
				b.Fatal(reduceErr)
			}
			benchmarkOperatorSink = operator
		}
	})

	b.Run("PureReduce/"+summary.DatasetID, func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			operator, reduceErr := stateReducer.ReduceToCapturingStates(ctx, preloadedGraph)
			if reduceErr != nil {
				b.Fatal(reduceErr)
			}
			benchmarkOperatorSink = operator
		}
	})
}

func assertBenchmarkOperatorSanity(b *testing.B, family graph.OperatorFamily, op graph.BoundaryOperator) {
	b.Helper()
	for r, row := range op.Values {
		rowSum := 0.0
		for c, val := range row {
			require.False(b, math.IsNaN(val), "NaN at (%d,%d)", r, c)
			rowSum += val
		}
		if family == graph.OperatorFamilyMarkovTransition {
			require.InDelta(b, 1.0, rowSum, 1e-9, "Markov row %d sum", r)
		}
	}
}

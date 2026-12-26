package sqliteadapter

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

var (
	benchmarkOperatorSink graph.BoundaryOperator
	benchmarkGraphSink    graph.SystemGraph
)

func resolveSeededDatabasePath() string {
	if configured := os.Getenv("DGS_DB_PATH"); configured != "" {
		return configured
	}
	return filepath.Join("..", "..", "..", "data", "dgs.db")
}

// BenchmarkReduceSeededDatasets benchmarks Go StateReducer across every dataset
// seeded by benchmarks/seed_db.py, reporting three isolated timings on a warm
// SQLite page cache over the shared read-write connection pool (foreign_keys=1,
// busy_timeout=5000ms, WAL mode from seed_db.py):
//   - DBRead:          SQLite row scan + graph assembly only
//   - DBReadAndReduce: SQLite row scan + in-memory StateReducer reduction
//   - PureReduce:      in-memory StateReducer reduction only
//
// Before timing each dataset, the pre-flight phase verifies exact numerical
// parity (<= 1e-9) against an independent dense Gaussian-elimination Schur
// reference solver.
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

	// Pre-flight check: verify reduction succeeds, satisfies finite/domain invariants,
	// and matches an independent dense Gaussian-elimination reference within 1e-9.
	baseline, err := stateReducer.ReduceToCapturingStates(ctx, preloadedGraph)
	require.NoError(b, err)
	require.Len(b, baseline.Values, summary.CapturingCount)
	assertBenchmarkOperatorParity(b, preloadedGraph, baseline, summary.CapturingCount)

	b.Run("DBRead/"+summary.DatasetID, func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			systemGraph, loadErr := repo.LoadSystemGraph(ctx, summary.DatasetID)
			if loadErr != nil {
				b.Fatal(loadErr)
			}
			benchmarkGraphSink = systemGraph
		}
	})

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

func assertBenchmarkOperatorParity(
	b *testing.B,
	g graph.SystemGraph,
	op graph.BoundaryOperator,
	expectedDim int,
) {
	b.Helper()
	require.Len(b, op.Values, expectedDim)
	for r, row := range op.Values {
		require.Len(b, row, expectedDim, "row %d column count", r)
		rowSum := 0.0
		for c, val := range row {
			require.False(b, math.IsNaN(val), "NaN at (%d,%d)", r, c)
			require.False(b, math.IsInf(val, 0), "Inf at (%d,%d)", r, c)
			if g.OperatorFamily == graph.OperatorFamilyMarkovTransition {
				require.GreaterOrEqual(b, val, -1e-12, "negative Markov entry at (%d,%d)", r, c)
			}
			rowSum += val
		}
		if g.OperatorFamily == graph.OperatorFamilyMarkovTransition {
			require.InDelta(b, 1.0, rowSum, 1e-9, "Markov row %d sum", r)
		}
	}

	ref := referenceDenseBoundaryOperator(b, g)
	for r := range expectedDim {
		for c := range expectedDim {
			require.InDelta(b, ref[r][c], op.Values[r][c], 1e-9,
				"dense Schur reference mismatch at (%d,%d) for family %s", r, c, g.OperatorFamily)
		}
	}
}

// referenceDenseBoundaryOperator computes the exact M×M boundary operator using
// independent partial-pivoting Gaussian elimination over dense blocks (A, B, C, D)
// so benchmark parity does not depend on StateReducer's 2×2 elimination kernel.
func referenceDenseBoundaryOperator(b *testing.B, g graph.SystemGraph) [][]float64 {
	b.Helper()
	m := len(g.CapturingStates)
	nodeToIdx := make(map[graph.NodeID]int, m+len(g.Edges))
	for i, id := range g.CapturingStates {
		nodeToIdx[id] = i
	}
	var internal []graph.NodeID
	seenInternal := make(map[graph.NodeID]struct{})
	for _, e := range g.Edges {
		for _, id := range []graph.NodeID{e.SourceNode, e.TargetNode} {
			if _, isCap := nodeToIdx[id]; !isCap {
				if _, seen := seenInternal[id]; !seen {
					seenInternal[id] = struct{}{}
					internal = append(internal, id)
				}
			}
		}
	}
	sort.Slice(internal, func(i, j int) bool { return internal[i] < internal[j] })
	for i, id := range internal {
		nodeToIdx[id] = m + i
	}

	n := m + len(internal)
	full := make([][]float64, n)
	for i := range n {
		full[i] = make([]float64, n)
	}
	for _, e := range g.Edges {
		full[nodeToIdx[e.SourceNode]][nodeToIdx[e.TargetNode]] += e.Weight
	}

	k := len(internal)
	out := make([][]float64, m)
	for i := range m {
		out[i] = make([]float64, m)
		copy(out[i], full[i][:m])
	}
	if k == 0 {
		return out
	}

	// Build augmented [M_DD | C] where M_DD = D (linear) or (I - D) (Markov/DAG).
	aug := make([][]float64, k)
	isFundamental := g.OperatorFamily == graph.OperatorFamilyMarkovTransition ||
		g.OperatorFamily == graph.OperatorFamilyAcyclicPath
	for i := range k {
		row := make([]float64, k+m)
		for j := range k {
			val := full[m+i][m+j]
			if isFundamental {
				if i == j {
					row[j] = 1.0 - val
				} else {
					row[j] = -val
				}
			} else {
				row[j] = val
			}
		}
		copy(row[k:], full[m+i][:m])
		aug[i] = row
	}

	// Partial-pivoting Gauss-Jordan elimination: solves M_DD * X = C.
	for col := range k {
		pivotRow := col
		pivotAbs := math.Abs(aug[col][col])
		for r := col + 1; r < k; r++ {
			if abs := math.Abs(aug[r][col]); abs > pivotAbs {
				pivotAbs = abs
				pivotRow = r
			}
		}
		require.Greater(b, pivotAbs, 1e-14, "singular dense reference pivot at col %d", col)
		if pivotRow != col {
			aug[col], aug[pivotRow] = aug[pivotRow], aug[col]
		}
		invPivot := 1.0 / aug[col][col]
		for j := col; j < k+m; j++ {
			aug[col][j] *= invPivot
		}
		for r := range k {
			if r == col {
				continue
			}
			factor := aug[r][col]
			if factor == 0 {
				continue
			}
			for j := col; j < k+m; j++ {
				aug[r][j] -= factor * aug[col][j]
			}
		}
	}

	// Combine: S = A - B*X (linear) or S = A + B*X (Markov/DAG).
	sign := -1.0
	if isFundamental {
		sign = 1.0
	}
	for i := range m {
		for j := range m {
			acc := 0.0
			for p := range k {
				acc += full[i][m+p] * aug[p][k+j]
			}
			out[i][j] += sign * acc
		}
	}
	return out
}

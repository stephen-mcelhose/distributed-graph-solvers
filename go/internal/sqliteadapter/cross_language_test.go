package sqliteadapter

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

type parityReference struct {
	DatasetID       string       `json:"dataset_id"`
	OperatorFamily  string       `json:"operator_family"`
	CapturingStates []int64      `json:"capturing_states"`
	Values          [][]*float64 `json:"values"` // nil encodes +Inf
}

// TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer verifies end-to-end
// wire-string and numerical parity across Python migrations/seeding, SQLite,
// Go sqliteadapter, and Go StateReducer for all 4 SQL OperatorFamily values.
func TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer(t *testing.T) {
	dbPath := os.Getenv("DGS_PARITY_DB")
	refPath := os.Getenv("DGS_PARITY_REF")
	if dbPath == "" || refPath == "" {
		t.Skip("set DGS_PARITY_DB and DGS_PARITY_REF (or run 'make integration-check') to run cross-language parity")
	}

	refFile, err := os.OpenInRoot(filepath.Dir(refPath), filepath.Base(refPath))
	require.NoError(t, err)
	defer func() {
		_ = refFile.Close()
	}()
	rawRef, err := io.ReadAll(refFile)
	require.NoError(t, err)

	var references []parityReference
	require.NoError(t, json.Unmarshal(rawRef, &references))
	require.Len(t, references, 4)

	ctx := t.Context()
	repo, err := Open(ctx, dbPath)
	require.NoError(t, err)
	defer func() {
		_ = repo.Close()
	}()

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	require.NoError(t, err)

	for _, ref := range references {
		t.Run("MUST match Python reference for "+ref.OperatorFamily, func(t *testing.T) {
			systemGraph, loadErr := repo.LoadSystemGraph(ctx, ref.DatasetID)
			require.NoError(t, loadErr)
			require.Equal(t, graph.OperatorFamily(ref.OperatorFamily), systemGraph.OperatorFamily)

			got, reduceErr := stateReducer.ReduceToCapturingStates(ctx, systemGraph)
			require.NoError(t, reduceErr)
			assertParityMatrix(t, ref.Values, got.Values)
		})
	}
}

func assertParityMatrix(t *testing.T, want [][]*float64, got [][]float64) {
	t.Helper()
	require.Len(t, got, len(want))
	for r := range want {
		require.Len(t, got[r], len(want[r]))
		for c := range want[r] {
			if want[r][c] == nil {
				require.True(t, math.IsInf(got[r][c], 1), "expected +Inf at (%d,%d), got %v", r, c, got[r][c])
			} else {
				require.InDelta(t, *want[r][c], got[r][c], 1e-11)
			}
		}
	}
}

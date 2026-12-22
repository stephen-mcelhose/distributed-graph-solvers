package sqliteadapter

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

type parityReference struct {
	DatasetID       string      `json:"dataset_id"`
	OperatorFamily  string      `json:"operator_family"`
	CapturingStates []int64     `json:"capturing_states"`
	Values          [][]float64 `json:"values"`
}

// TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer verifies end-to-end
// wire-string and numerical parity across Python migrations/seeding, SQLite,
// Go sqliteadapter, and Go StateReducer for all 3 canonical OperatorFamily values.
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
	require.Len(t, references, 3)

	ctx := t.Context()
	repo, err := Open(ctx, dbPath)
	require.NoError(t, err)
	defer func() {
		_ = repo.Close()
	}()

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	require.NoError(t, err)

	for _, ref := range references {
		t.Run("MUST match Python/LAPACK for "+ref.OperatorFamily, func(t *testing.T) {
			systemGraph, loadErr := repo.LoadSystemGraph(ctx, ref.DatasetID)
			require.NoError(t, loadErr)
			require.Equal(t, graph.OperatorFamily(ref.OperatorFamily), systemGraph.OperatorFamily)

			got, reduceErr := stateReducer.ReduceToCapturingStates(ctx, systemGraph)
			require.NoError(t, reduceErr)
			require.Len(t, got.Values, len(ref.Values))

			for r := range ref.Values {
				require.Len(t, got.Values[r], len(ref.Values[r]))
				for c := range ref.Values[r] {
					require.InDelta(t, ref.Values[r][c], got.Values[r][c], 1e-11)
				}
			}
		})
	}
}

package sqliteadapter

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

type parityReference struct {
	DatasetID       string  `json:"dataset_id"`
	OperatorFamily  string  `json:"operator_family"`
	CapturingStates []int64 `json:"capturing_states"`
	Values          [][]any `json:"values"` // float64, "+Inf", or "-Inf"
}

// TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer verifies end-to-end
// wire-string and numerical parity across Python migrations/seeding, SQLite
// SqliteSemiringReducer, Go sqliteadapter, and Go StateReducer /
// ReduceSemiringToCapturingStates for ALL 9 SQL OperatorFamily values.
func TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer(t *testing.T) {
	dbPath := os.Getenv("DGS_PARITY_DB")
	refPath := os.Getenv("DGS_PARITY_REF")
	if dbPath == "" || refPath == "" {
		t.Skip("set DGS_PARITY_DB and DGS_PARITY_REF (or run 'make integration-check') to run cross-language parity")
	}

	refFile, err := os.OpenInRoot(filepath.Dir(refPath), filepath.Base(refPath))
	require.NoError(t, err)
	defer func() { _ = refFile.Close() }()
	rawRef, err := io.ReadAll(refFile)
	require.NoError(t, err)

	var references []parityReference
	require.NoError(t, json.Unmarshal(rawRef, &references))
	require.Len(t, references, 9)

	ctx := t.Context()
	repo, err := Open(ctx, dbPath)
	require.NoError(t, err)
	defer func() { _ = repo.Close() }()

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	require.NoError(t, err)

	for _, ref := range references {
		t.Run("MUST match SQLite reference for "+ref.OperatorFamily, func(t *testing.T) {
			systemGraph, loadErr := repo.LoadSystemGraph(ctx, ref.DatasetID)
			require.NoError(t, loadErr)
			require.Equal(t, graph.OperatorFamily(ref.OperatorFamily), systemGraph.OperatorFamily)

			gotValues, reduceErr := reduceForParity(ctx, stateReducer, systemGraph)
			require.NoError(t, reduceErr)
			assertParityMatrix(t, ref.Values, gotValues)
		})
	}
}

func reduceForParity(
	ctx context.Context,
	stateReducer *reducer.StateReducer,
	sg graph.SystemGraph,
) ([][]float64, error) {
	switch sg.OperatorFamily {
	case graph.OperatorFamilyEquilibrium,
		graph.OperatorFamilyMarkovTransition,
		graph.OperatorFamilyAcyclicPath,
		graph.OperatorFamilyTropicalMinPlus:
		op, err := stateReducer.ReduceToCapturingStates(ctx, sg)
		return op.Values, err
	case graph.OperatorFamilyTropicalMaxPlus:
		res, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.TropicalMaxPlus{}, toFloatSemiringGraph(sg), reducer.TropicalMaxPlusGuard())
		return res.Values, err
	case graph.OperatorFamilyBottleneck:
		res, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Bottleneck{}, toFloatSemiringGraph(sg), reducer.SemiringGuard[float64]{})
		return res.Values, err
	case graph.OperatorFamilySumProduct:
		res, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.SumProduct{}, toFloatSemiringGraph(sg), reducer.SumProductGuard())
		return res.Values, err
	case graph.OperatorFamilyMaxProduct:
		res, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.MaxProduct{}, toFloatSemiringGraph(sg), reducer.MaxProductGuard())
		return res.Values, err
	case graph.OperatorFamilyBoolean:
		edges := make([]reducer.SemiringEdge[bool], len(sg.Edges))
		for i, e := range sg.Edges {
			edges[i] = reducer.SemiringEdge[bool]{SourceNode: e.SourceNode, TargetNode: e.TargetNode, Weight: e.Weight != 0}
		}
		res, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Boolean{}, reducer.SemiringGraph[bool]{
			CapturingStates: sg.CapturingStates,
			Edges:           edges,
		}, reducer.SemiringGuard[bool]{})
		if err != nil {
			return nil, err
		}
		out := make([][]float64, len(res.Values))
		for r, row := range res.Values {
			out[r] = make([]float64, len(row))
			for c, v := range row {
				if v {
					out[r][c] = 1.0
				}
			}
		}
		return out, nil
	default:
		return nil, nil
	}
}

func toFloatSemiringGraph(sg graph.SystemGraph) reducer.SemiringGraph[float64] {
	edges := make([]reducer.SemiringEdge[float64], len(sg.Edges))
	for i, e := range sg.Edges {
		edges[i] = reducer.SemiringEdge[float64]{SourceNode: e.SourceNode, TargetNode: e.TargetNode, Weight: e.Weight}
	}
	return reducer.SemiringGraph[float64]{
		CapturingStates: sg.CapturingStates,
		Edges:           edges,
	}
}

func assertParityMatrix(t *testing.T, want [][]any, got [][]float64) {
	t.Helper()
	require.Len(t, got, len(want))
	for r := range want {
		require.Len(t, got[r], len(want[r]))
		for c := range want[r] {
			switch v := want[r][c].(type) {
			case string:
				if v == "+Inf" {
					require.True(t, math.IsInf(got[r][c], 1), "expected +Inf at (%d,%d), got %v", r, c, got[r][c])
				} else {
					require.True(t, math.IsInf(got[r][c], -1), "expected -Inf at (%d,%d), got %v", r, c, got[r][c])
				}
			case float64:
				require.InDelta(t, v, got[r][c], 1e-11)
			default:
				t.Fatalf("unexpected encoded parity value %T at (%d,%d)", v, r, c)
			}
		}
	}
}

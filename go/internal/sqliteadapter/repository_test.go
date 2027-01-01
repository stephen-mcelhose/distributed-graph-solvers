package sqliteadapter

import (
	"database/sql"
	"io/fs"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
)

func openMigratedMemoryDB(t *testing.T) *sql.DB {
	t.Helper()

	database, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = database.Close()
	})

	migrationsFS := os.DirFS("../../../migrations")
	entries, err := fs.ReadDir(migrationsFS, ".")
	require.NoError(t, err)

	applied := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		schemaSQL, readErr := fs.ReadFile(migrationsFS, entry.Name())
		require.NoError(t, readErr)
		_, execErr := database.ExecContext(t.Context(), string(schemaSQL))
		require.NoError(t, execErr)
		applied++
	}
	require.Positive(t, applied)
	return database
}

func seedDataset(
	t *testing.T,
	database *sql.DB,
	datasetID string,
	description string,
	nodeCount int,
	storageMode string,
	operatorKind string,
	capturingStates []graph.NodeID,
	edges []graph.Edge,
) {
	t.Helper()

	_, err := database.ExecContext(
		t.Context(),
		`INSERT INTO matrix_datasets (
			dataset_id, description, node_count, storage_mode, operator_kind, seed
		) VALUES (?, ?, ?, ?, ?, ?)`,
		datasetID, description, nodeCount, storageMode, operatorKind, 42,
	)
	require.NoError(t, err)

	for positionIdx, nodeID := range capturingStates {
		_, err = database.ExecContext(
			t.Context(),
			`INSERT INTO dataset_capturing_states (dataset_id, position_idx, node_id)
			 VALUES (?, ?, ?)`,
			datasetID, positionIdx, int64(nodeID),
		)
		require.NoError(t, err)
	}

	for _, edge := range edges {
		_, err = database.ExecContext(
			t.Context(),
			`INSERT INTO system_matrix (dataset_id, row_idx, col_idx, cell_value)
			 VALUES (?, ?, ?, ?)`,
			datasetID, int64(edge.SourceNode), int64(edge.TargetNode), edge.Weight,
		)
		require.NoError(t, err)
	}
}

func TestTranslateOperatorKind(t *testing.T) {
	type testCase struct {
		name         string
		operatorKind string
		wantFamily   graph.OperatorFamily
		wantErr      bool
	}

	testCases := []testCase{
		{
			name:         "equilibrium_linear_schur maps to equilibrium",
			operatorKind: "equilibrium_linear_schur",
			wantFamily:   graph.OperatorFamilyEquilibrium,
		},
		{
			name:         "markov_absorbing maps to markov transition",
			operatorKind: "markov_absorbing",
			wantFamily:   graph.OperatorFamilyMarkovTransition,
		},
		{
			name:         "dag_path maps to acyclic path",
			operatorKind: "dag_path",
			wantFamily:   graph.OperatorFamilyAcyclicPath,
		},
		{
			name:         "tropical_min_plus maps to experimental tropical min-plus",
			operatorKind: "tropical_min_plus",
			wantFamily:   graph.OperatorFamilyTropicalMinPlus,
		},
		{
			name:         "unknown operator kind returns error",
			operatorKind: "unknown_kind",
			wantErr:      true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := translateOperatorKind(tc.operatorKind)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantFamily, got)
		})
	}
}

func TestTranslateStorageMode(t *testing.T) {
	type testCase struct {
		name        string
		storageMode string
		wantMode    measurement.StorageMode
		wantErr     bool
	}

	testCases := []testCase{
		{
			name:        "sparse maps to StorageModeSparse",
			storageMode: "sparse",
			wantMode:    measurement.StorageModeSparse,
		},
		{
			name:        "dense maps to StorageModeDense",
			storageMode: "dense",
			wantMode:    measurement.StorageModeDense,
		},
		{
			name:        "unknown storage mode returns error",
			storageMode: "compressed",
			wantErr:     true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := translateStorageMode(tc.storageMode)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantMode, got)
		})
	}
}

func TestValidateReductionRunRecord(t *testing.T) {
	validErr := 1e-14
	negErr := -1e-6
	nanErr := math.NaN()
	infErr := math.Inf(1)

	type testCase struct {
		name    string
		record  ReductionRunRecord
		wantErr bool
	}

	testCases := []testCase{
		{
			name: "empty run ID returns error",
			record: ReductionRunRecord{
				DatasetID:  "ds1",
				SolverName: "GoStateReducer",
			},
			wantErr: true,
		},
		{
			name: "empty dataset ID returns error",
			record: ReductionRunRecord{
				RunID:      "run-1",
				SolverName: "GoStateReducer",
			},
			wantErr: true,
		},
		{
			name: "empty solver name returns error",
			record: ReductionRunRecord{
				RunID:     "run-1",
				DatasetID: "ds1",
			},
			wantErr: true,
		},
		{
			name: "negative elimination passes returns error",
			record: ReductionRunRecord{
				RunID:             "run-1",
				DatasetID:         "ds1",
				SolverName:        "GoStateReducer",
				EliminationPasses: -1,
			},
			wantErr: true,
		},
		{
			name: "negative elapsed millis returns error",
			record: ReductionRunRecord{
				RunID:         "run-1",
				DatasetID:     "ds1",
				SolverName:    "GoStateReducer",
				ElapsedMillis: -0.5,
			},
			wantErr: true,
		},
		{
			name: "NaN elapsed millis returns error",
			record: ReductionRunRecord{
				RunID:         "run-1",
				DatasetID:     "ds1",
				SolverName:    "GoStateReducer",
				ElapsedMillis: math.NaN(),
			},
			wantErr: true,
		},
		{
			name: "negative max abs error returns error",
			record: ReductionRunRecord{
				RunID:       "run-1",
				DatasetID:   "ds1",
				SolverName:  "GoStateReducer",
				MaxAbsError: &negErr,
			},
			wantErr: true,
		},
		{
			name: "NaN max abs error returns error",
			record: ReductionRunRecord{
				RunID:       "run-1",
				DatasetID:   "ds1",
				SolverName:  "GoStateReducer",
				MaxAbsError: &nanErr,
			},
			wantErr: true,
		},
		{
			name: "Inf max abs error returns error",
			record: ReductionRunRecord{
				RunID:       "run-1",
				DatasetID:   "ds1",
				SolverName:  "GoStateReducer",
				MaxAbsError: &infErr,
			},
			wantErr: true,
		},
		{
			name: "valid record with nil max abs error succeeds",
			record: ReductionRunRecord{
				RunID:             "run-1",
				DatasetID:         "ds1",
				SolverName:        "GoStateReducer",
				EliminationPasses: 4,
				ElapsedMillis:     0.25,
			},
		},
		{
			name: "valid record with finite max abs error succeeds",
			record: ReductionRunRecord{
				RunID:             "run-2",
				DatasetID:         "ds1",
				SolverName:        "GoStateReducer",
				EliminationPasses: 4,
				ElapsedMillis:     0.25,
				MaxAbsError:       &validErr,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateReductionRunRecord(tc.record)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestOpenAndNewRepository(t *testing.T) {
	t.Run("MUST error when database path is empty", func(t *testing.T) {
		_, err := Open(t.Context(), "")
		require.Error(t, err)
	})

	t.Run("MUST error when database handle is nil", func(t *testing.T) {
		_, err := NewRepository(nil)
		require.Error(t, err)
	})

	t.Run("MUST open and close in-memory database cleanly", func(t *testing.T) {
		repo, err := Open(t.Context(), ":memory:")
		require.NoError(t, err)
		require.NoError(t, repo.Close())
	})

	t.Run("MUST enable foreign_keys and reject orphan reduction run via Open", func(t *testing.T) {
		repo, err := Open(t.Context(), ":memory:")
		require.NoError(t, err)
		defer func() {
			_ = repo.Close()
		}()

		schemaSQL, err := os.ReadFile("../../../migrations/0001_system_matrix.sql")
		require.NoError(t, err)
		_, err = repo.database.ExecContext(t.Context(), string(schemaSQL))
		require.NoError(t, err)

		err = repo.RecordReductionRun(t.Context(), ReductionRunRecord{
			RunID:             "orphan-run",
			DatasetID:         "nonexistent_dataset",
			SolverName:        "GoStateReducer",
			EliminationPasses: 1,
			ElapsedMillis:     0.1,
		})
		require.Error(t, err)
	})

	t.Run("MUST not close caller-owned database handle", func(t *testing.T) {
		database := openMigratedMemoryDB(t)
		repo, err := NewRepository(database)
		require.NoError(t, err)
		require.NoError(t, repo.Close())
		require.NoError(t, database.PingContext(t.Context()))
	})
}

func TestRepository_LoadSystemGraph(t *testing.T) {
	type testCase struct {
		name      string
		setup     func(t *testing.T, database *sql.DB)
		datasetID string
		wantGraph graph.SystemGraph
		wantErr   bool
	}

	testCases := []testCase{
		{
			name:      "MUST error when dataset ID is empty",
			datasetID: "",
			wantErr:   true,
		},
		{
			name:      "MUST error when dataset does not exist",
			datasetID: "missing_dataset",
			wantErr:   true,
		},
		{
			name: "MUST load experimental tropical_min_plus dataset",
			setup: func(t *testing.T, database *sql.DB) {
				seedDataset(
					t, database,
					"tropical_1", "tropical", 2, "sparse", "tropical_min_plus",
					[]graph.NodeID{1},
					[]graph.Edge{{SourceNode: 1, TargetNode: 1, Weight: 1.0}},
				)
			},
			datasetID: "tropical_1",
			wantGraph: graph.SystemGraph{
				DatasetID:       "tropical_1",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1},
				Edges:           []graph.Edge{{SourceNode: 1, TargetNode: 1, Weight: 1.0}},
			},
		},
		{
			name: "MUST error when dataset has no capturing states",
			setup: func(t *testing.T, database *sql.DB) {
				seedDataset(
					t, database,
					"no_cap", "missing cap", 2, "sparse", "equilibrium_linear_schur",
					nil,
					[]graph.Edge{{SourceNode: 1, TargetNode: 1, Weight: 2.0}},
				)
			},
			datasetID: "no_cap",
			wantErr:   true,
		},
		{
			name: "MUST error when system_matrix contains non-finite cell value",
			setup: func(t *testing.T, database *sql.DB) {
				seedDataset(
					t, database,
					"inf_cell", "non-finite", 2, "sparse", "equilibrium_linear_schur",
					[]graph.NodeID{1},
					nil,
				)
				_, err := database.ExecContext(
					t.Context(),
					`INSERT INTO system_matrix (dataset_id, row_idx, col_idx, cell_value)
					 VALUES ('inf_cell', 1, 1, 1e999)`,
				)
				require.NoError(t, err)
			},
			datasetID: "inf_cell",
			wantErr:   true,
		},
		{
			name: "MUST preserve caller capturing-state order and deterministic edge order",
			setup: func(t *testing.T, database *sql.DB) {
				seedDataset(
					t, database,
					"reordered_cap", "reordered", 5, "sparse", "equilibrium_linear_schur",
					[]graph.NodeID{5, 1, 3},
					[]graph.Edge{
						{SourceNode: 3, TargetNode: 5, Weight: -0.5},
						{SourceNode: 1, TargetNode: 1, Weight: 4.0},
						{SourceNode: 1, TargetNode: 3, Weight: -1.0},
					},
				)
			},
			datasetID: "reordered_cap",
			wantGraph: graph.SystemGraph{
				DatasetID:       "reordered_cap",
				OperatorFamily:  graph.OperatorFamilyEquilibrium,
				CapturingStates: graph.CapturingStates{5, 1, 3},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 1, Weight: 4.0},
					{SourceNode: 1, TargetNode: 3, Weight: -1.0},
					{SourceNode: 3, TargetNode: 5, Weight: -0.5},
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			database := openMigratedMemoryDB(t)
			if tc.setup != nil {
				tc.setup(t, database)
			}
			repo, err := NewRepository(database)
			require.NoError(t, err)

			got, err := repo.LoadSystemGraph(t.Context(), tc.datasetID)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantGraph, got)
		})
	}
}

func TestRepository_ListDatasets(t *testing.T) {
	t.Run("MUST return empty slice when no datasets exist", func(t *testing.T) {
		database := openMigratedMemoryDB(t)
		repo, err := NewRepository(database)
		require.NoError(t, err)

		got, err := repo.ListDatasets(t.Context())
		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("MUST return summaries ordered by storage_mode, operator_kind, node_count, dataset_id", func(t *testing.T) {
		database := openMigratedMemoryDB(t)
		seedDataset(
			t, database,
			"sparse_n20", "sparse 20", 20, "sparse", "equilibrium_linear_schur",
			[]graph.NodeID{1, 2, 3, 4},
			[]graph.Edge{{SourceNode: 1, TargetNode: 1, Weight: 2.0}},
		)
		seedDataset(
			t, database,
			"dense_n10", "dense 10", 10, "dense", "equilibrium_linear_schur",
			[]graph.NodeID{1, 2},
			[]graph.Edge{
				{SourceNode: 1, TargetNode: 1, Weight: 2.0},
				{SourceNode: 2, TargetNode: 2, Weight: 3.0},
			},
		)
		seedDataset(
			t, database,
			"sparse_markov_n10", "markov 10", 10, "sparse", "markov_absorbing",
			[]graph.NodeID{1, 2},
			[]graph.Edge{{SourceNode: 1, TargetNode: 2, Weight: 1.0}},
		)

		repo, err := NewRepository(database)
		require.NoError(t, err)

		got, err := repo.ListDatasets(t.Context())
		require.NoError(t, err)
		require.Len(t, got, 3)

		assert.Equal(t, DatasetSummary{
			DatasetID:      "dense_n10",
			Description:    "dense 10",
			NodeCount:      10,
			CapturingCount: 2,
			EdgeCount:      2,
			StorageMode:    measurement.StorageModeDense,
			OperatorFamily: graph.OperatorFamilyEquilibrium,
		}, got[0])
		assert.Equal(t, DatasetSummary{
			DatasetID:      "sparse_n20",
			Description:    "sparse 20",
			NodeCount:      20,
			CapturingCount: 4,
			EdgeCount:      1,
			StorageMode:    measurement.StorageModeSparse,
			OperatorFamily: graph.OperatorFamilyEquilibrium,
		}, got[1])
		assert.Equal(t, DatasetSummary{
			DatasetID:      "sparse_markov_n10",
			Description:    "markov 10",
			NodeCount:      10,
			CapturingCount: 2,
			EdgeCount:      1,
			StorageMode:    measurement.StorageModeSparse,
			OperatorFamily: graph.OperatorFamilyMarkovTransition,
		}, got[2])
	})
}

func TestRepository_RecordReductionRun(t *testing.T) {
	database := openMigratedMemoryDB(t)
	seedDataset(
		t, database,
		"ds_run", "run test", 4, "sparse", "equilibrium_linear_schur",
		[]graph.NodeID{1, 2},
		[]graph.Edge{{SourceNode: 1, TargetNode: 1, Weight: 4.0}},
	)
	repo, err := NewRepository(database)
	require.NoError(t, err)

	t.Run("MUST reject invalid reduction run record", func(t *testing.T) {
		err := repo.RecordReductionRun(t.Context(), ReductionRunRecord{})
		require.Error(t, err)
	})

	t.Run("MUST persist reduction run record with nullable and non-null max_abs_error", func(t *testing.T) {
		maxErr := 2.5e-15
		require.NoError(t, repo.RecordReductionRun(t.Context(), ReductionRunRecord{
			RunID:             "run-with-err",
			DatasetID:         "ds_run",
			SolverName:        "GoStateReducer",
			EliminationPasses: 1,
			ElapsedMillis:     0.12,
			MaxAbsError:       &maxErr,
		}))
		require.NoError(t, repo.RecordReductionRun(t.Context(), ReductionRunRecord{
			RunID:             "run-without-err",
			DatasetID:         "ds_run",
			SolverName:        "GoStateReducer",
			EliminationPasses: 1,
			ElapsedMillis:     0.11,
		}))

		var count int
		err := database.QueryRowContext(
			t.Context(),
			`SELECT COUNT(*) FROM reduction_runs WHERE dataset_id = 'ds_run'`,
		).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 2, count)
	})
}

func TestRepository_EndToEndWithStateReducer(t *testing.T) {
	database := openMigratedMemoryDB(t)

	// 4-node sparse SPD graph with zero direct (1,2) edge:
	//   A = diag(4, 4), B = [[-1, 0], [-1, 0]], C = [[-1, -1], [0, 0]], D = diag(2, 2)
	//   S = A - B * D^-1 * C = [[3.5, -0.5], [-0.5, 3.5]]
	seedDataset(
		t, database,
		"sparse_fillin_4", "sparse fill-in", 4, "sparse", "equilibrium_linear_schur",
		[]graph.NodeID{2, 1},
		[]graph.Edge{
			{SourceNode: 1, TargetNode: 1, Weight: 4.0},
			{SourceNode: 2, TargetNode: 2, Weight: 4.0},
			{SourceNode: 3, TargetNode: 3, Weight: 2.0},
			{SourceNode: 4, TargetNode: 4, Weight: 2.0},
			{SourceNode: 1, TargetNode: 3, Weight: -1.0},
			{SourceNode: 3, TargetNode: 1, Weight: -1.0},
			{SourceNode: 2, TargetNode: 3, Weight: -1.0},
			{SourceNode: 3, TargetNode: 2, Weight: -1.0},
		},
	)

	repo, err := NewRepository(database)
	require.NoError(t, err)

	systemGraph, err := repo.LoadSystemGraph(t.Context(), "sparse_fillin_4")
	require.NoError(t, err)

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	require.NoError(t, err)

	operator, err := stateReducer.ReduceToCapturingStates(t.Context(), systemGraph)
	require.NoError(t, err)
	require.Equal(t, graph.CapturingStates{2, 1}, operator.CapturingStates)

	val22, ok := operator.At(2, 2)
	require.True(t, ok)
	val21, ok := operator.At(2, 1)
	require.True(t, ok)
	assert.InDelta(t, 3.5, val22, 1e-12)
	assert.InDelta(t, -0.5, val21, 1e-12)
}

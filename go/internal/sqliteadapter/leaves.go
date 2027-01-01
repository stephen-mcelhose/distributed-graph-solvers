package sqliteadapter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
	"github.com/stephen-mcelhose/star-schur/graph"
)

type datasetHeader struct {
	datasetID    string
	description  string
	nodeCount    int
	storageMode  string
	operatorKind string
}

func buildSQLiteDSN(databasePath string) string {
	const pragmas = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	if databasePath == ":memory:" {
		return "file::memory:?" + pragmas
	}
	if strings.Contains(databasePath, "?") {
		return databasePath + "&" + pragmas
	}
	return databasePath + "?" + pragmas
}

func openSQLiteConnection(ctx context.Context, databasePath string) (*sql.DB, error) {
	database, err := sql.Open("sqlite", buildSQLiteDSN(databasePath))
	if err != nil {
		return nil, fmt.Errorf("open sqlite database %q: %w", databasePath, err)
	}
	if databasePath == ":memory:" {
		database.SetMaxOpenConns(1)
	}
	if err := database.PingContext(ctx); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping sqlite database %q: %w", databasePath, err)
	}
	return database, nil
}

func queryDatasetSummaries(ctx context.Context, database *sql.DB) ([]DatasetSummary, error) {
	rows, err := database.QueryContext(
		ctx,
		`SELECT
			d.dataset_id,
			d.description,
			d.node_count,
			d.storage_mode,
			d.operator_kind,
			(SELECT COUNT(*) FROM dataset_capturing_states c WHERE c.dataset_id = d.dataset_id) AS capturing_count,
			(SELECT COUNT(*) FROM system_matrix m WHERE m.dataset_id = d.dataset_id) AS edge_count
		FROM matrix_datasets d
		ORDER BY d.storage_mode, d.operator_kind, d.node_count, d.dataset_id`,
	)
	if err != nil {
		return nil, fmt.Errorf("query matrix_datasets: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var summaries []DatasetSummary
	for rows.Next() {
		var (
			datasetID      string
			description    string
			nodeCount      int
			rawStorageMode string
			rawOpKind      string
			capturingCount int
			edgeCount      int
		)
		if err := rows.Scan(
			&datasetID,
			&description,
			&nodeCount,
			&rawStorageMode,
			&rawOpKind,
			&capturingCount,
			&edgeCount,
		); err != nil {
			return nil, fmt.Errorf("scan dataset summary: %w", err)
		}

		storageMode, err := translateStorageMode(rawStorageMode)
		if err != nil {
			return nil, fmt.Errorf("dataset %q: %w", datasetID, err)
		}
		operatorFamily, err := translateOperatorKind(rawOpKind)
		if err != nil {
			return nil, fmt.Errorf("dataset %q: %w", datasetID, err)
		}

		summaries = append(summaries, DatasetSummary{
			DatasetID:      datasetID,
			Description:    description,
			NodeCount:      nodeCount,
			CapturingCount: capturingCount,
			EdgeCount:      edgeCount,
			StorageMode:    storageMode,
			OperatorFamily: operatorFamily,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dataset summaries: %w", err)
	}
	return summaries, nil
}

func readDatasetHeader(
	ctx context.Context,
	database *sql.DB,
	datasetID string,
) (datasetHeader, error) {
	var header datasetHeader
	err := database.QueryRowContext(
		ctx,
		`SELECT dataset_id, description, node_count, storage_mode, operator_kind
		 FROM matrix_datasets
		 WHERE dataset_id = ?`,
		datasetID,
	).Scan(
		&header.datasetID,
		&header.description,
		&header.nodeCount,
		&header.storageMode,
		&header.operatorKind,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return datasetHeader{}, fmt.Errorf("dataset %q not found", datasetID)
	}
	if err != nil {
		return datasetHeader{}, fmt.Errorf("read dataset header %q: %w", datasetID, err)
	}
	return header, nil
}

const (
	sqlOperatorTropicalMaxPlus graph.OperatorFamily = "tropical_max_plus"
	sqlOperatorBottleneck      graph.OperatorFamily = "bottleneck"
	sqlOperatorSumProduct      graph.OperatorFamily = "sum_product"
	sqlOperatorMaxProduct      graph.OperatorFamily = "max_product"
	sqlOperatorBoolean         graph.OperatorFamily = "boolean"
)

func translateOperatorKind(operatorKind string) (graph.OperatorFamily, error) {
	family := graph.OperatorFamily(operatorKind)
	if family.IsValid() {
		return family, nil
	}
	switch family {
	case sqlOperatorTropicalMaxPlus,
		sqlOperatorBottleneck,
		sqlOperatorSumProduct,
		sqlOperatorMaxProduct,
		sqlOperatorBoolean:
		return family, nil
	default:
		return "", fmt.Errorf("unsupported SQL operator_kind %q", operatorKind)
	}
}

func translateStorageMode(storageMode string) (measurement.StorageMode, error) {
	switch storageMode {
	case "sparse":
		return measurement.StorageModeSparse, nil
	case "dense":
		return measurement.StorageModeDense, nil
	default:
		return "", fmt.Errorf("unsupported SQL storage_mode %q", storageMode)
	}
}

func readOrderedCapturingStates(
	ctx context.Context,
	database *sql.DB,
	datasetID string,
) (graph.CapturingStates, error) {
	rows, err := database.QueryContext(
		ctx,
		`SELECT node_id
		 FROM dataset_capturing_states
		 WHERE dataset_id = ?
		 ORDER BY position_idx ASC`,
		datasetID,
	)
	if err != nil {
		return nil, fmt.Errorf("query capturing states for %q: %w", datasetID, err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var capturingStates graph.CapturingStates
	for rows.Next() {
		var nodeID int64
		if err := rows.Scan(&nodeID); err != nil {
			return nil, fmt.Errorf("scan capturing state for %q: %w", datasetID, err)
		}
		capturingStates = append(capturingStates, graph.NodeID(nodeID))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate capturing states for %q: %w", datasetID, err)
	}
	if len(capturingStates) == 0 {
		return nil, fmt.Errorf("dataset %q has no capturing states", datasetID)
	}
	return capturingStates, nil
}

func readSystemMatrixEdges(
	ctx context.Context,
	database *sql.DB,
	datasetID string,
) ([]graph.Edge, error) {
	rows, err := database.QueryContext(
		ctx,
		`SELECT row_idx, col_idx, cell_value
		 FROM system_matrix
		 WHERE dataset_id = ?
		 ORDER BY row_idx ASC, col_idx ASC`,
		datasetID,
	)
	if err != nil {
		return nil, fmt.Errorf("query system_matrix edges for %q: %w", datasetID, err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var edges []graph.Edge
	for rows.Next() {
		var (
			rowIdx    int64
			colIdx    int64
			cellValue float64
		)
		if err := rows.Scan(&rowIdx, &colIdx, &cellValue); err != nil {
			return nil, fmt.Errorf("scan edge for %q: %w", datasetID, err)
		}
		if math.IsNaN(cellValue) || math.IsInf(cellValue, 0) {
			return nil, fmt.Errorf(
				"dataset %q edge (%d -> %d) has non-finite weight %v",
				datasetID, rowIdx, colIdx, cellValue,
			)
		}
		edges = append(edges, graph.Edge{
			SourceNode: graph.NodeID(rowIdx),
			TargetNode: graph.NodeID(colIdx),
			Weight:     cellValue,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate edges for %q: %w", datasetID, err)
	}
	return edges, nil
}

func isFiniteNonNegative(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

func validateReductionRunRecord(record ReductionRunRecord) error {
	if record.RunID == "" {
		return errors.New("run ID cannot be empty")
	}
	if record.DatasetID == "" {
		return errors.New("dataset ID cannot be empty")
	}
	if record.SolverName == "" {
		return errors.New("solver name cannot be empty")
	}
	if record.EliminationPasses < 0 {
		return fmt.Errorf("elimination passes cannot be negative: %d", record.EliminationPasses)
	}
	if !isFiniteNonNegative(record.ElapsedMillis) {
		return fmt.Errorf("elapsed millis must be finite and non-negative: %v", record.ElapsedMillis)
	}
	if record.MaxAbsError != nil && !isFiniteNonNegative(*record.MaxAbsError) {
		return fmt.Errorf("max abs error must be finite and non-negative: %v", *record.MaxAbsError)
	}
	return nil
}

func insertReductionRun(
	ctx context.Context,
	database *sql.DB,
	record ReductionRunRecord,
) error {
	var nullableMaxErr sql.NullFloat64
	if record.MaxAbsError != nil {
		nullableMaxErr = sql.NullFloat64{Float64: *record.MaxAbsError, Valid: true}
	}
	_, err := database.ExecContext(
		ctx,
		`INSERT INTO reduction_runs (
			run_id, dataset_id, solver_name, elimination_passes, elapsed_ms, max_abs_error
		) VALUES (?, ?, ?, ?, ?, ?)`,
		record.RunID,
		record.DatasetID,
		record.SolverName,
		record.EliminationPasses,
		record.ElapsedMillis,
		nullableMaxErr,
	)
	if err != nil {
		return fmt.Errorf("insert reduction run %q: %w", record.RunID, err)
	}
	return nil
}

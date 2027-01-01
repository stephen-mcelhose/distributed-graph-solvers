// Package sqliteadapter reads seeded operational system graphs and records
// reduction benchmark runs against the SQLite schema defined in migrations/.
package sqliteadapter

import (
	"context"
	"database/sql"
	"errors"

	_ "modernc.org/sqlite" // Register pure-Go SQLite database/sql driver.

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
	"github.com/stephen-mcelhose/star-schur/graph"
)

// DatasetSummary describes a single seeded matrix dataset stored in SQLite.
type DatasetSummary struct {
	DatasetID      string
	Description    string
	NodeCount      int
	CapturingCount int
	EdgeCount      int
	StorageMode    measurement.StorageMode
	OperatorFamily graph.OperatorFamily
}

// ReductionRunRecord captures the measured result of reducing one dataset.
type ReductionRunRecord struct {
	RunID             string
	DatasetID         string
	SolverName        string
	EliminationPasses int
	ElapsedMillis     float64
	MaxAbsError       *float64
}

// Repository loads SystemGraphs and persists benchmark runs against SQLite.
type Repository struct {
	database     *sql.DB
	ownsDatabase bool
}

// Open connects to a SQLite database at databasePath, verifies connectivity,
// and returns a Repository that closes the underlying connection on Close.
func Open(ctx context.Context, databasePath string) (*Repository, error) {
	if databasePath == "" {
		return nil, errors.New("database path cannot be empty")
	}

	database, err := openSQLiteConnection(ctx, databasePath)
	if err != nil {
		return nil, err
	}

	return &Repository{
		database:     database,
		ownsDatabase: true,
	}, nil
}

// NewRepository wraps an existing *sql.DB connection without taking ownership
// of closing it.
func NewRepository(database *sql.DB) (*Repository, error) {
	if database == nil {
		return nil, errors.New("sqlite database handle cannot be nil")
	}
	return &Repository{
		database:     database,
		ownsDatabase: false,
	}, nil
}

// Close closes the underlying *sql.DB if this Repository opened it via Open.
func (r *Repository) Close() error {
	if !r.ownsDatabase || r.database == nil {
		return nil
	}
	return r.database.Close()
}

// ListDatasets returns metadata summaries for every seeded dataset, ordered by
// storage mode, operator kind, node count, and dataset identifier.
func (r *Repository) ListDatasets(ctx context.Context) ([]DatasetSummary, error) {
	return queryDatasetSummaries(ctx, r.database)
}

// LoadSystemGraph reads a single dataset's metadata, caller-ordered Capturing
// States, and weighted coupling edges into an immutable graph.SystemGraph.
func (r *Repository) LoadSystemGraph(
	ctx context.Context,
	datasetID string,
) (graph.SystemGraph, error) {
	if datasetID == "" {
		return graph.SystemGraph{}, errors.New("dataset ID cannot be empty")
	}

	header, err := readDatasetHeader(ctx, r.database, datasetID)
	if err != nil {
		return graph.SystemGraph{}, err
	}

	operatorFamily, err := translateOperatorKind(header.operatorKind)
	if err != nil {
		return graph.SystemGraph{}, err
	}

	capturingStates, err := readOrderedCapturingStates(ctx, r.database, datasetID)
	if err != nil {
		return graph.SystemGraph{}, err
	}

	edges, err := readSystemMatrixEdges(ctx, r.database, datasetID)
	if err != nil {
		return graph.SystemGraph{}, err
	}

	return graph.SystemGraph{
		DatasetID:       header.datasetID,
		OperatorFamily:  operatorFamily,
		CapturingStates: capturingStates,
		Edges:           edges,
	}, nil
}

// RecordReductionRun validates and inserts a measured solver run into reduction_runs.
func (r *Repository) RecordReductionRun(
	ctx context.Context,
	record ReductionRunRecord,
) error {
	if err := validateReductionRunRecord(record); err != nil {
		return err
	}
	return insertReductionRun(ctx, r.database, record)
}

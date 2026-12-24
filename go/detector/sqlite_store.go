package detector

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// StoredProposal represents a row persisted in the SQLite
// suggested_optimizations table (migrations/0002_telemetry_schema.sql).
type StoredProposal struct {
	OptID             int64
	DetectorID        string
	TargetKnob        string
	SuggestedDelta    float64
	CalibrationStatus string
}

// SQLiteCalibrationStore persists detector registrations and
// CalibrationProposals against the migrations/0002_telemetry_schema.sql tables.
type SQLiteCalibrationStore struct {
	db *sql.DB
}

// NewSQLiteCalibrationStore wraps an existing *sql.DB handle.
func NewSQLiteCalibrationStore(db *sql.DB) (*SQLiteCalibrationStore, error) {
	if db == nil {
		return nil, errors.New("sqlite database handle cannot be nil")
	}
	return &SQLiteCalibrationStore{db: db}, nil
}

// RegisterDetector inserts or updates a detector row in detector_decoders.
func (s *SQLiteCalibrationStore) RegisterDetector(
	ctx context.Context,
	detectorID string,
	semiringType SemiringType,
	datasetID *string,
) error {
	if detectorID == "" {
		return errors.New("detector ID cannot be empty")
	}
	if !semiringType.IsValid() {
		return fmt.Errorf("unsupported detector semiring_type %q", semiringType)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO detector_decoders (detector_id, semiring_type, dataset_id)
		VALUES (?, ?, ?)
		ON CONFLICT(detector_id) DO UPDATE SET
			semiring_type = excluded.semiring_type,
			dataset_id = excluded.dataset_id
	`, detectorID, string(semiringType), datasetID)
	return err
}

// RecordProposal validates and inserts proposal into suggested_optimizations
// with status PENDING_APPROVAL, returning its assigned opt_id.
func (s *SQLiteCalibrationStore) RecordProposal(
	ctx context.Context,
	proposal CalibrationProposal,
) (int64, error) {
	if err := validateProposal(proposal); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO suggested_optimizations (detector_id, target_knob, suggested_delta)
		VALUES (?, ?, ?)
	`, proposal.DetectorID, proposal.TargetKnob, proposal.SuggestedDelta)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListPendingProposals returns all PENDING_APPROVAL proposals for detectorID
// ordered deterministically by opt_id.
func (s *SQLiteCalibrationStore) ListPendingProposals(
	ctx context.Context,
	detectorID string,
) ([]StoredProposal, error) {
	if detectorID == "" {
		return nil, errors.New("detector ID cannot be empty")
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT opt_id, detector_id, target_knob, suggested_delta, calibration_status
		FROM suggested_optimizations
		WHERE detector_id = ? AND calibration_status = 'PENDING_APPROVAL'
		ORDER BY opt_id ASC
	`, detectorID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []StoredProposal
	for rows.Next() {
		var p StoredProposal
		if err := rows.Scan(&p.OptID, &p.DetectorID, &p.TargetKnob, &p.SuggestedDelta, &p.CalibrationStatus); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

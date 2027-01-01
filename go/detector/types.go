package detector

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
	"github.com/stephen-mcelhose/star-schur/graph"
)

// SemiringType matches the CHECK constraint on detector_decoders.semiring_type
// in migrations/0004_expand_semiring_operator_kinds.sql.
type SemiringType string

// Supported detector semiring_type identifiers matching migrations/0004.
const (
	SemiringEquilibriumLinearSchur SemiringType = "equilibrium_linear_schur"
	SemiringMarkovAbsorbing        SemiringType = "markov_absorbing"
	SemiringDAGPath                SemiringType = "dag_path"
	SemiringTropicalMinPlus        SemiringType = "tropical_min_plus"
	SemiringTropicalMaxPlus        SemiringType = "tropical_max_plus"
	SemiringBottleneck             SemiringType = "bottleneck"
	SemiringSumProduct             SemiringType = "sum_product"
	SemiringMaxProduct             SemiringType = "max_product"
	SemiringProbability            SemiringType = "probability"
	SemiringBoolean                SemiringType = "boolean"
)

// IsValid reports whether s is a schema-valid detector semiring_type.
func (s SemiringType) IsValid() bool {
	switch s {
	case SemiringEquilibriumLinearSchur,
		SemiringMarkovAbsorbing,
		SemiringDAGPath,
		SemiringTropicalMinPlus,
		SemiringTropicalMaxPlus,
		SemiringBottleneck,
		SemiringSumProduct,
		SemiringMaxProduct,
		SemiringProbability,
		SemiringBoolean:
		return true
	default:
		return false
	}
}

// CalibrationProposal is a structured optimization request emitted by a
// Detector for human or automated approval in suggested_optimizations.
type CalibrationProposal struct {
	DetectorID     string
	WindowID       string
	TargetKnob     string
	SuggestedDelta float64
	Confidence     float64
	Evidence       string
}

// Detector evaluates a NormalizedBatch telemetry window and emits zero or more
// CalibrationProposals when a boundary regression or regime shift is detected.
type Detector interface {
	// ID returns the unique stable identifier for this detector instance.
	ID() string
	// Semiring returns the algebraic operator family this detector evaluates.
	Semiring() SemiringType
	// Evaluate inspects a normalized telemetry batch and returns any calibration proposals.
	Evaluate(ctx context.Context, batch adapter.NormalizedBatch) ([]CalibrationProposal, error)
}

// HygienePolicy controls how detectors gate proposals on
// [measurement.DiagnoseMetricWindow] before emitting calibrations.
type HygienePolicy struct {
	// RequireCleanWindow suppresses proposals when NodeMetrics are empty or
	// fail CompletenessRatio >= MinCompleteness.
	RequireCleanWindow bool
	MinCompleteness    float64
	StorageMode        measurement.StorageMode
}

// DefaultHygienePolicy returns a balanced pre-flight gate requiring at least
// 80% timestamp completeness (matching measurement.DiagnoseMetricWindow).
func DefaultHygienePolicy() HygienePolicy {
	return HygienePolicy{
		RequireCleanWindow: true,
		MinCompleteness:    0.8,
		StorageMode:        measurement.StorageModeSparse,
	}
}

func validateHygienePolicy(policy HygienePolicy) error {
	if !policy.RequireCleanWindow {
		return nil
	}
	if !(0.0 < policy.MinCompleteness && policy.MinCompleteness <= 1.0) {
		return fmt.Errorf("MinCompleteness must be in (0, 1] when RequireCleanWindow is true, got %v", policy.MinCompleteness)
	}
	if policy.StorageMode != "" && !policy.StorageMode.IsValid() {
		return fmt.Errorf("unsupported storage mode %q", policy.StorageMode)
	}
	return nil
}

func checkWindowHygiene(
	batch adapter.NormalizedBatch,
	policy HygienePolicy,
) (bool, measurement.HygieneReport, error) {
	if !policy.RequireCleanWindow {
		return true, measurement.HygieneReport{CompletenessRatio: 1.0}, nil
	}
	if len(batch.NodeMetrics) == 0 {
		return false, measurement.HygieneReport{CompletenessRatio: 0.0}, nil
	}
	mode := policy.StorageMode
	if mode == "" {
		mode = measurement.StorageModeSparse
	}
	report, err := measurement.DiagnoseMetricWindow(batch.NodeMetrics, mode)
	if err != nil {
		return false, measurement.HygieneReport{}, err
	}
	if report.CompletenessRatio < policy.MinCompleteness {
		return false, report, nil
	}
	return true, report, nil
}

func validateProposal(p CalibrationProposal) error {
	if p.DetectorID == "" {
		return errors.New("proposal detector ID cannot be empty")
	}
	if p.TargetKnob == "" {
		return errors.New("proposal target knob cannot be empty")
	}
	if !(math.Abs(p.SuggestedDelta) < math.Inf(1)) {
		return fmt.Errorf("proposal suggested delta must be finite, got %v", p.SuggestedDelta)
	}
	if !(0.0 <= p.Confidence && p.Confidence <= 1.0) {
		return fmt.Errorf("proposal confidence must be in [0, 1], got %v", p.Confidence)
	}
	return nil
}

func formatNodeLabel(registry *adapter.NodeRegistry, id graph.NodeID) string {
	if registry != nil {
		if name, ok := registry.Name(id); ok {
			return name
		}
	}
	return fmt.Sprintf("node_%d", id)
}

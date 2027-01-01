package detector

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter/otel"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// PathShiftConfig configures a PathShiftDetector.
//
// Set IncludeSojourn only when TransitionEvent.Weight represents pure transit
// latency (not inclusive child span duration, which already includes target
// self time).
type PathShiftConfig struct {
	DetectorID          string
	Aggregation         measurement.EdgeAggregation
	IncludeSojourn      bool
	RegressionThreshold float64
	Hygiene             HygienePolicy
}

// PathShiftDetector monitors reduced TropicalMinPlus shortest-path boundary
// costs across telemetry windows and emits CalibrationProposals whenever a
// boundary pair (src -> dst) regresses beyond RegressionThreshold (or becomes
// unreachable) relative to the established baseline window.
type PathShiftDetector struct {
	cfg      PathShiftConfig
	baseline *reducer.Result[float64]
}

// NewPathShiftDetector validates cfg and constructs a PathShiftDetector.
func NewPathShiftDetector(cfg PathShiftConfig) (*PathShiftDetector, error) {
	if cfg.DetectorID == "" {
		return nil, errors.New("detector ID cannot be empty")
	}
	if !cfg.Aggregation.IsValid() {
		return nil, fmt.Errorf("unsupported edge aggregation %q", cfg.Aggregation)
	}
	if !(0.0 <= cfg.RegressionThreshold && cfg.RegressionThreshold < math.Inf(1)) {
		return nil, fmt.Errorf("regression threshold must be finite and non-negative, got %v", cfg.RegressionThreshold)
	}
	if err := validateHygienePolicy(cfg.Hygiene); err != nil {
		return nil, err
	}
	return &PathShiftDetector{cfg: cfg}, nil
}

// ID returns the detector's stable identifier.
func (d *PathShiftDetector) ID() string { return d.cfg.DetectorID }

// Semiring returns SemiringTropicalMinPlus.
func (d *PathShiftDetector) Semiring() SemiringType { return SemiringTropicalMinPlus }

// Evaluate reduces batch onto its CapturingStates using routing.ReduceShortestPaths
// (optionally folding per-node self_time_ms), gating on HygienePolicy.
//
// The first clean window (or any window whose CapturingStates change) establishes
// the baseline RouteTable and emits no proposals. Subsequent clean windows emit
// a CalibrationProposal for every boundary pair (src -> dst) whose finite cost
// increased by strictly more than RegressionThreshold or became unreachable (+Inf).
func (d *PathShiftDetector) Evaluate(
	ctx context.Context,
	batch adapter.NormalizedBatch,
) ([]CalibrationProposal, error) {
	clean, report, err := checkWindowHygiene(batch, d.cfg.Hygiene)
	if err != nil {
		return nil, err
	}
	if !clean {
		return nil, nil
	}

	table, err := d.reduceWindow(ctx, batch)
	if err != nil {
		return nil, err
	}
	if d.baseline == nil || !slices.Equal(d.baseline.CapturingStates, table.CapturingStates) {
		d.baseline = &table
		return nil, nil
	}
	return d.compareAgainstBaseline(batch, table, report.CompletenessRatio), nil
}

func (d *PathShiftDetector) reduceWindow(
	ctx context.Context,
	batch adapter.NormalizedBatch,
) (reducer.Result[float64], error) {
	sg, err := measurement.BuildSemiringTransitionGraph(batch.Window, batch.Transitions, d.cfg.Aggregation)
	if err != nil {
		return reducer.Result[float64]{}, err
	}
	if d.cfg.IncludeSojourn && len(batch.NodeMetrics) > 0 {
		sojourn, err := measurement.MeanNodeMetric(batch.NodeMetrics, otel.MetricSelfTimeMS)
		if err != nil {
			return reducer.Result[float64]{}, err
		}
		sg, err = measurement.FoldTargetDwellTime(sg, sojourn)
		if err != nil {
			return reducer.Result[float64]{}, err
		}
	}

	solver := reducer.Solver[float64, semiring.TropicalMinPlus]{
		Rig:   semiring.TropicalMinPlus{},
		Guard: reducer.TropicalMinPlusGuard(),
	}
	return solver.Reduce(ctx, sg)
}

func (d *PathShiftDetector) compareAgainstBaseline(
	batch adapter.NormalizedBatch,
	current reducer.Result[float64],
	completeness float64,
) []CalibrationProposal {
	var proposals []CalibrationProposal
	for _, src := range current.CapturingStates {
		for _, dst := range current.CapturingStates {
			if src == dst {
				continue
			}
			if prop, ok := d.evaluatePair(batch, current, src, dst, completeness); ok {
				proposals = append(proposals, prop)
			}
		}
	}
	return proposals
}

func (d *PathShiftDetector) evaluatePair(
	batch adapter.NormalizedBatch,
	current reducer.Result[float64],
	src, dst graph.NodeID,
	completeness float64,
) (CalibrationProposal, bool) {
	baseCost, baseOK := d.baseline.At(src, dst)
	curCost, curOK := current.At(src, dst)
	if !baseOK || !curOK || !(math.Abs(baseCost) < math.Inf(1)) {
		return CalibrationProposal{}, false
	}

	knob := fmt.Sprintf("route:%s->%s",
		formatNodeLabel(batch.Registry, src),
		formatNodeLabel(batch.Registry, dst),
	)

	// Finite baseline regressing to +Inf is a total boundary route outage.
	if math.IsInf(curCost, 1) {
		return CalibrationProposal{
			DetectorID:     d.cfg.DetectorID,
			WindowID:       batch.Window.WindowID,
			TargetKnob:     knob,
			SuggestedDelta: math.Max(baseCost, 1.0),
			Confidence:     completeness,
			Evidence:       fmt.Sprintf("boundary route became unreachable (+Inf from baseline %.3f)", baseCost),
		}, true
	}
	if !(math.Abs(curCost) < math.Inf(1)) {
		return CalibrationProposal{}, false
	}

	delta := curCost - baseCost
	if !(delta > d.cfg.RegressionThreshold) {
		return CalibrationProposal{}, false
	}
	return CalibrationProposal{
		DetectorID:     d.cfg.DetectorID,
		WindowID:       batch.Window.WindowID,
		TargetKnob:     knob,
		SuggestedDelta: delta,
		Confidence:     completeness,
		Evidence:       fmt.Sprintf("boundary cost increased from %.3f to %.3f (+%.3f)", baseCost, curCost, delta),
	}, true
}

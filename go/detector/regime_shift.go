package detector

import (
	"context"
	"errors"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/viterbi"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

// RegimeShiftConfig configures a RegimeShiftDetector.
type RegimeShiftConfig struct {
	DetectorID string
	Hygiene    HygienePolicy
}

// RegimeShiftDetector tracks the MAP boundary belief state across sequential
// telemetry windows using viterbi.ReduceMAPLikelihoods and StepMAP, emitting a
// CalibrationProposal whenever the dominant CapturingState shifts.
type RegimeShiftDetector struct {
	cfg            RegimeShiftConfig
	belief         []float64
	lastDominant   graph.NodeID
	hasInitialized bool
}

// NewRegimeShiftDetector validates cfg and constructs a RegimeShiftDetector.
func NewRegimeShiftDetector(cfg RegimeShiftConfig) (*RegimeShiftDetector, error) {
	if cfg.DetectorID == "" {
		return nil, errors.New("detector ID cannot be empty")
	}
	return &RegimeShiftDetector{cfg: cfg}, nil
}

// ID returns the detector's stable identifier.
func (d *RegimeShiftDetector) ID() string { return d.cfg.DetectorID }

// Semiring returns SemiringProbability.
func (d *RegimeShiftDetector) Semiring() SemiringType { return SemiringProbability }

// Evaluate aggregates batch into a row-stochastic Markov graph, reduces hidden
// interior states via viterbi.ReduceMAPLikelihoods, and advances the boundary
// belief via StepMAP. When the dominant CapturingState changes from the prior
// clean window, it emits a CalibrationProposal naming the regime transition.
func (d *RegimeShiftDetector) Evaluate(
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

	table, err := reduceBatchToLikelihoodTable(ctx, batch)
	if err != nil {
		return nil, err
	}

	m := len(table.CheckpointStates)
	if !d.hasInitialized || len(d.belief) != m {
		d.belief = uniformBelief(m)
	}

	nextBelief, err := table.StepMAP(d.belief)
	if err != nil {
		return nil, err
	}
	normalized := normalizeBelief(nextBelief)
	domIdx, domProb := argmaxBelief(normalized)
	domNode := table.CheckpointStates[domIdx]

	var proposals []CalibrationProposal
	if d.hasInitialized && domNode != d.lastDominant {
		knob := fmt.Sprintf("regime:%s->%s",
			formatNodeLabel(batch.Registry, d.lastDominant),
			formatNodeLabel(batch.Registry, domNode),
		)
		proposals = append(proposals, CalibrationProposal{
			DetectorID:     d.cfg.DetectorID,
			WindowID:       batch.Window.WindowID,
			TargetKnob:     knob,
			SuggestedDelta: domProb,
			Confidence:     report.CompletenessRatio,
			Evidence: fmt.Sprintf("MAP regime shifted from %s to %s (posterior=%.3f)",
				formatNodeLabel(batch.Registry, d.lastDominant),
				formatNodeLabel(batch.Registry, domNode),
				domProb,
			),
		})
	}

	d.belief = normalized
	d.lastDominant = domNode
	d.hasInitialized = true
	return proposals, nil
}

func reduceBatchToLikelihoodTable(
	ctx context.Context,
	batch adapter.NormalizedBatch,
) (viterbi.LikelihoodTable, error) {
	mg, err := measurement.BuildMarkovTransitionGraph(batch.Window, batch.Transitions)
	if err != nil {
		return viterbi.LikelihoodTable{}, err
	}
	transitions := make([]viterbi.Transition, len(mg.Edges))
	for i, e := range mg.Edges {
		transitions[i] = viterbi.Transition{From: e.SourceNode, To: e.TargetNode, Weight: e.Weight}
	}
	return viterbi.ReduceMAPLikelihoods(ctx, viterbi.Trellis{
		CheckpointStates: mg.CapturingStates,
		Transitions:      transitions,
		Zones:            mg.Subdomains,
	})
}

func uniformBelief(m int) []float64 {
	b := make([]float64, m)
	w := 1.0 / float64(m)
	for i := range b {
		b[i] = w
	}
	return b
}

func normalizeBelief(raw []float64) []float64 {
	sum := 0.0
	for _, v := range raw {
		sum += v
	}
	if !(sum > 0.0) {
		return uniformBelief(len(raw))
	}
	out := make([]float64, len(raw))
	for i, v := range raw {
		out[i] = v / sum
	}
	return out
}

func argmaxBelief(belief []float64) (int, float64) {
	bestIdx := 0
	bestVal := belief[0]
	for i := 1; i < len(belief); i++ {
		if belief[i] > bestVal {
			bestVal = belief[i]
			bestIdx = i
		}
	}
	return bestIdx, bestVal
}

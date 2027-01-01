package detector

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
	cfg                 RegimeShiftConfig
	belief              []float64
	lastCapturingStates graph.CapturingStates
	lastDominant        graph.NodeID
	hasInitialized      bool
}

// NewRegimeShiftDetector validates cfg and constructs a RegimeShiftDetector.
func NewRegimeShiftDetector(cfg RegimeShiftConfig) (*RegimeShiftDetector, error) {
	if cfg.DetectorID == "" {
		return nil, errors.New("detector ID cannot be empty")
	}
	if err := validateHygienePolicy(cfg.Hygiene); err != nil {
		return nil, err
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
// clean window over the same CapturingStates, it emits a CalibrationProposal
// naming the regime transition.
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
	stateSpaceChanged := !d.hasInitialized || !slices.Equal(d.lastCapturingStates, table.CheckpointStates)
	if stateSpaceChanged {
		d.belief = uniformBelief(m)
		d.lastCapturingStates = slices.Clone(table.CheckpointStates)
		d.hasInitialized = false
	}

	nextBelief, err := table.StepMAP(d.belief)
	if err != nil {
		return nil, err
	}
	normalized, survived := normalizeBelief(nextBelief)
	if !survived {
		d.belief = uniformBelief(m)
		d.hasInitialized = false
		d.lastDominant = 0
		return nil, nil
	}

	domIdx, domScore := argmaxBelief(normalized, table.CheckpointStates, d.lastDominant, d.hasInitialized)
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
			SuggestedDelta: domScore,
			Confidence:     report.CompletenessRatio,
			Evidence: fmt.Sprintf("MAP regime shifted from %s to %s (MAP score=%.3f)",
				formatNodeLabel(batch.Registry, d.lastDominant),
				formatNodeLabel(batch.Registry, domNode),
				domScore,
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

func normalizeBelief(raw []float64) ([]float64, bool) {
	sum := 0.0
	for _, v := range raw {
		sum += v
	}
	if !(sum > 0.0) {
		return nil, false
	}
	out := make([]float64, len(raw))
	for i, v := range raw {
		out[i] = v / sum
	}
	return out, true
}

// argmaxBelief selects the index of the maximum MAP score, preserving
// lastDominant on exact ties to avoid spurious shift proposals.
func argmaxBelief(
	belief []float64,
	states graph.CapturingStates,
	lastDominant graph.NodeID,
	hasLast bool,
) (int, float64) {
	bestIdx := 0
	bestVal := belief[0]
	for i := 1; i < len(belief); i++ {
		if belief[i] > bestVal {
			bestVal = belief[i]
			bestIdx = i
		} else if hasLast && belief[i] == bestVal && states[i] == lastDominant {
			bestIdx = i
		}
	}
	return bestIdx, bestVal
}

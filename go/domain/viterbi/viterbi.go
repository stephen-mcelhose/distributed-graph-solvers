package viterbi

import (
	"context"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
)

// Transition represents a directed HMM/trellis transition from From to To
// weighted by a probability in [0, 1] (for ReduceMAPLikelihoods) or a
// log-probability <= 0 (for ReduceLogMarginals).
type Transition struct {
	From   graph.NodeID
	To     graph.NodeID
	Weight float64
}

// Trellis defines an HMM state transition graph with designated CheckpointStates
// (CapturingStates) and optional Zones (Subdomains) for parallel reduction.
type Trellis struct {
	CheckpointStates graph.CapturingStates
	Transitions      []Transition
	Zones            map[graph.NodeID]graph.SubdomainID
}

// LikelihoodTable holds the reduced M×M boundary probability matrix in [0, 1]
// aligned strictly to CheckpointStates order (from ReduceMAPLikelihoods).
type LikelihoodTable struct {
	CheckpointStates  graph.CapturingStates
	Values            [][]float64
	EliminationPasses int
}

// At looks up the reduced transition score from src to dst checkpoint state.
func (t LikelihoodTable) At(src, dst graph.NodeID) (float64, bool) {
	return reducer.Result[float64]{CapturingStates: t.CheckpointStates, Values: t.Values}.At(src, dst)
}

// LogMarginalTable holds the reduced M×M boundary log-probability matrix in
// (-∞, 0] aligned strictly to CheckpointStates order (from ReduceLogMarginals).
// It is intentionally distinct from LikelihoodTable so callers cannot pass a
// log-space matrix into probability-space StepMAP.
type LogMarginalTable struct {
	CheckpointStates  graph.CapturingStates
	Values            [][]float64
	EliminationPasses int
}

// At looks up the reduced log-likelihood score from src to dst checkpoint state.
func (t LogMarginalTable) At(src, dst graph.NodeID) (float64, bool) {
	return reducer.Result[float64]{CapturingStates: t.CheckpointStates, Values: t.Values}.At(src, dst)
}

// StepMAP advances a boundary state probability vector belief (aligned to
// CheckpointStates) by one macro-step across the pre-reduced Max-Product table:
//
//	next[j] = max_i (belief[i] * Values[i][j])
//
// It returns an error if len(belief) != len(t.CheckpointStates), Values is
// malformed, or any belief entry is negative or non-finite.
func (t LikelihoodTable) StepMAP(belief []float64) ([]float64, error) {
	if err := t.validateStepInputs(belief); err != nil {
		return nil, err
	}
	m := len(t.CheckpointStates)
	next := make([]float64, m)
	for j := range m {
		best := 0.0
		for i := range m {
			if cand := belief[i] * t.Values[i][j]; cand > best {
				best = cand
			}
		}
		next[j] = best
	}
	return next, nil
}

// ReduceMAPLikelihoods eliminates all interior hidden states in trellis using
// [semiring.MaxProduct] (max, ×) with [reducer.MaxProductGuard], returning the
// maximum-likelihood path score between every pair of CheckpointStates:
//
//	S = A ⊕ (B ⊗ D* ⊗ C)   under (max, ×)
//
// Transition weights MUST be finite probabilities in [0, 1]; for deep trellises where products may underflow float64, prefer [NewLogMAPTrellisSolver] or [NewNegLogMAPTrellisSolver].
func ReduceMAPLikelihoods(ctx context.Context, trellis Trellis) (LikelihoodTable, error) {
	if err := validateProbabilities(trellis.Transitions); err != nil {
		return LikelihoodTable{}, err
	}
	res, err := NewMAPTrellisSolver().Reduce(ctx, buildTrellisSemiringGraph(trellis))
	if err != nil {
		return LikelihoodTable{}, err
	}
	return LikelihoodTable{
		CheckpointStates:  res.CapturingStates,
		Values:            res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

// ReduceLogMarginals eliminates all interior hidden states in trellis using
// [semiring.Log] (logaddexp, +), returning the numerically stable total
// log-likelihood between every pair of CheckpointStates.
//
// Transition weights MUST be <= 0.0 (rejecting positive, NaN, and +Inf).
// Negative infinity (-Inf) represents Log.Zero() (an absent transition) and is
// omitted cleanly when building the graph.
func ReduceLogMarginals(ctx context.Context, trellis Trellis) (LogMarginalTable, error) {
	if err := validateLogProbabilities(trellis.Transitions); err != nil {
		return LogMarginalTable{}, err
	}
	res, err := NewLogForwardMarginalSolver().Reduce(ctx, buildLogTrellisSemiringGraph(trellis))
	if err != nil {
		return LogMarginalTable{}, err
	}
	return LogMarginalTable{
		CheckpointStates:  res.CapturingStates,
		Values:            res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

func validateProbabilities(transitions []Transition) error {
	for _, tr := range transitions {
		if !(0.0 <= tr.Weight && tr.Weight <= 1.0) {
			return fmt.Errorf("transition (%d -> %d) probability must be in [0, 1], got %v", tr.From, tr.To, tr.Weight)
		}
	}
	return nil
}

func validateLogProbabilities(transitions []Transition) error {
	for _, tr := range transitions {
		if !(tr.Weight <= 0.0) {
			return fmt.Errorf("transition (%d -> %d) log-probability must be <= 0, got %v", tr.From, tr.To, tr.Weight)
		}
	}
	return nil
}

func buildLogTrellisSemiringGraph(trellis Trellis) reducer.SemiringGraph[float64] {
	edges := make([]reducer.SemiringEdge[float64], 0, len(trellis.Transitions))
	for _, tr := range trellis.Transitions {
		if math.IsInf(tr.Weight, -1) {
			continue // Log.Zero() (absent transition)
		}
		edges = append(edges, reducer.SemiringEdge[float64]{
			SourceNode: tr.From,
			TargetNode: tr.To,
			Weight:     tr.Weight,
		})
	}
	return reducer.SemiringGraph[float64]{
		CapturingStates: trellis.CheckpointStates,
		Edges:           edges,
		Subdomains:      trellis.Zones,
	}
}

func buildTrellisSemiringGraph(trellis Trellis) reducer.SemiringGraph[float64] {
	edges := make([]reducer.SemiringEdge[float64], len(trellis.Transitions))
	for i, tr := range trellis.Transitions {
		edges[i] = reducer.SemiringEdge[float64]{
			SourceNode: tr.From,
			TargetNode: tr.To,
			Weight:     tr.Weight,
		}
	}
	return MAPTrellisGraph{
		CapturingStates: trellis.CheckpointStates,
		Edges:           edges,
		Subdomains:      trellis.Zones,
	}
}

func (t LikelihoodTable) validateStepInputs(belief []float64) error {
	m := len(t.CheckpointStates)
	if len(belief) != m {
		return fmt.Errorf("belief length %d does not match checkpoint count %d", len(belief), m)
	}
	if len(t.Values) < m {
		return fmt.Errorf("likelihood table has %d rows, need %d", len(t.Values), m)
	}
	for i, b := range belief {
		if !(0.0 <= b && b < math.Inf(1)) {
			return fmt.Errorf("belief[%d] must be finite and non-negative, got %v", i, b)
		}
		if len(t.Values[i]) < m {
			return fmt.Errorf("likelihood table row %d has %d columns, need %d", i, len(t.Values[i]), m)
		}
		for j := range m {
			if v := t.Values[i][j]; !(0.0 <= v && v < math.Inf(1)) {
				return fmt.Errorf("likelihood table[%d][%d] must be finite and non-negative, got %v", i, j, v)
			}
		}
	}
	return nil
}

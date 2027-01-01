package viterbi_test

import (
	"context"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/viterbi"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// Example_dishonestCasinoHMM reproduces the Occasionally Dishonest Casino HMM
// (Durbin, Eddy, Krogh & Mitchison 1998, Biological Sequence Analysis, §3.2,
// https://doi.org/10.1017/CBO9780511790492) for the 3-roll sequence O = [6, 6, 1]:
//
//   - Initial probabilities: P(Fair) = 0.5, P(Loaded) = 0.5
//   - Transitions: Fair -> {Fair: 0.95, Loaded: 0.05}, Loaded -> {Fair: 0.10, Loaded: 0.90}
//   - Emissions:   Fair -> {1..6: 1/6}, Loaded -> {6: 0.5, 1..5: 0.1}
//
// Encoding the 3-roll trellis between Start (0) and End (1) checkpoint states:
//   - ReduceMAPLikelihoods (MaxProduct) yields 0.010125 (Loaded -> Loaded -> Loaded: 0.5*0.5 * 0.90*0.5 * 0.90*0.1).
//   - ReduceLogMarginals (Log) yields the exact forward total log-likelihood ln P(O) (P(O) = 0.015058).
func Example_dishonestCasinoHMM() {
	const (
		start  graph.NodeID = 0
		end    graph.NodeID = 1
		r1Fair graph.NodeID = 10
		r1Load graph.NodeID = 11
		r2Fair graph.NodeID = 20
		r2Load graph.NodeID = 21
		r3Fair graph.NodeID = 30
		r3Load graph.NodeID = 31

		fairEmit = 1.0 / 6.0
	)

	probTransitions := []viterbi.Transition{
		// Roll 1 (6): pi * e(6)
		{From: start, To: r1Fair, Weight: 0.5 * fairEmit},
		{From: start, To: r1Load, Weight: 0.5 * 0.5},
		// Roll 1 -> Roll 2 (6): a_ij * e_j(6)
		{From: r1Fair, To: r2Fair, Weight: 0.95 * fairEmit},
		{From: r1Fair, To: r2Load, Weight: 0.05 * 0.5},
		{From: r1Load, To: r2Fair, Weight: 0.10 * fairEmit},
		{From: r1Load, To: r2Load, Weight: 0.90 * 0.5},
		// Roll 2 -> Roll 3 (1): a_ij * e_j(1)
		{From: r2Fair, To: r3Fair, Weight: 0.95 * fairEmit},
		{From: r2Fair, To: r3Load, Weight: 0.05 * 0.1},
		{From: r2Load, To: r3Fair, Weight: 0.10 * fairEmit},
		{From: r2Load, To: r3Load, Weight: 0.90 * 0.1},
		// Termination to End checkpoint
		{From: r3Fair, To: end, Weight: 1.0},
		{From: r3Load, To: end, Weight: 1.0},
	}

	ctx := context.Background()
	mapTable, err := viterbi.ReduceMAPLikelihoods(ctx, viterbi.Trellis{
		CheckpointStates: []graph.NodeID{start, end},
		Transitions:      probTransitions,
	})
	if err != nil {
		panic(err)
	}
	mapLikelihood, _ := mapTable.At(start, end)

	// Same trellis in log-probability space computes the exact forward marginal P(O).
	logTransitions := make([]viterbi.Transition, len(probTransitions))
	for i, tr := range probTransitions {
		logTransitions[i] = viterbi.Transition{From: tr.From, To: tr.To, Weight: math.Log(tr.Weight)}
	}
	logTable, err := viterbi.ReduceLogMarginals(ctx, viterbi.Trellis{
		CheckpointStates: []graph.NodeID{start, end},
		Transitions:      logTransitions,
	})
	if err != nil {
		panic(err)
	}
	logMarginal, _ := logTable.At(start, end)

	fmt.Printf("MAP likelihood: %.6f\n", mapLikelihood)
	fmt.Printf("Forward marginal P(O): %.6f\n", math.Exp(logMarginal))
	// Output:
	// MAP likelihood: 0.010125
	// Forward marginal P(O): 0.015058
}

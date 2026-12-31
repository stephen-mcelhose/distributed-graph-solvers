package viterbi_test

import (
	"context"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/viterbi"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// Example_rabinerWeatherHMM reproduces the classic Rainy/Sunny Weather HMM
// (Rabiner 1989 / Jurafsky & Martin) for the 3-day observation sequence
// O = [walk, shop, clean]:
//
//   - Initial probabilities: P(Rainy)=0.6, P(Sunny)=0.4
//   - Transitions: Rainy->{Rainy:0.7, Sunny:0.3}, Sunny->{Rainy:0.4, Sunny:0.6}
//   - Emissions:   Rainy->{walk:0.1, shop:0.4, clean:0.5}, Sunny->{walk:0.6, shop:0.3, clean:0.1}
//
// Encoding the 3-day trellis between Start (0) and End (1) checkpoint states:
//   - ReduceMAPLikelihoods (MaxProduct) yields 0.01344 (Sunny -> Rainy -> Rainy: 0.4*0.6 * 0.4*0.4 * 0.7*0.5).
//   - ReduceLogMarginals (Log) yields the exact forward total log-likelihood ln P(O) (P(O) = 0.03361).
func Example_rabinerWeatherHMM() {
	const (
		start  graph.NodeID = 0
		end    graph.NodeID = 1
		d1Rain graph.NodeID = 10
		d1Sun  graph.NodeID = 11
		d2Rain graph.NodeID = 20
		d2Sun  graph.NodeID = 21
		d3Rain graph.NodeID = 30
		d3Sun  graph.NodeID = 31
	)

	probTransitions := []viterbi.Transition{
		// Day 1 (walk): pi * b(walk)
		{From: start, To: d1Rain, Weight: 0.6 * 0.1},
		{From: start, To: d1Sun, Weight: 0.4 * 0.6},
		// Day 1 -> Day 2 (shop): a_ij * b_j(shop)
		{From: d1Rain, To: d2Rain, Weight: 0.7 * 0.4},
		{From: d1Rain, To: d2Sun, Weight: 0.3 * 0.3},
		{From: d1Sun, To: d2Rain, Weight: 0.4 * 0.4},
		{From: d1Sun, To: d2Sun, Weight: 0.6 * 0.3},
		// Day 2 -> Day 3 (clean): a_ij * b_j(clean)
		{From: d2Rain, To: d3Rain, Weight: 0.7 * 0.5},
		{From: d2Rain, To: d3Sun, Weight: 0.3 * 0.1},
		{From: d2Sun, To: d3Rain, Weight: 0.4 * 0.5},
		{From: d2Sun, To: d3Sun, Weight: 0.6 * 0.1},
		// Day 3 -> End
		{From: d3Rain, To: end, Weight: 1.0},
		{From: d3Sun, To: end, Weight: 1.0},
	}

	logTransitions := make([]viterbi.Transition, len(probTransitions))
	for i, tr := range probTransitions {
		logTransitions[i] = viterbi.Transition{From: tr.From, To: tr.To, Weight: math.Log(tr.Weight)}
	}

	mapTbl, err := viterbi.ReduceMAPLikelihoods(context.Background(), viterbi.Trellis{
		CheckpointStates: graph.CapturingStates{start, end},
		Transitions:      probTransitions,
	})
	if err != nil {
		panic(err)
	}
	logTbl, err := viterbi.ReduceLogMarginals(context.Background(), viterbi.Trellis{
		CheckpointStates: graph.CapturingStates{start, end},
		Transitions:      logTransitions,
	})
	if err != nil {
		panic(err)
	}

	// Optimal MAP path is Sunny -> Rainy -> Rainy: 0.24 * 0.16 * 0.35 = 0.01344
	mapProb, _ := mapTbl.At(start, end)
	logProb, _ := logTbl.At(start, end)
	nextBelief, err := mapTbl.StepMAP([]float64{1.0, 0.0})
	if err != nil {
		panic(err)
	}

	fmt.Printf("MAP likelihood: %.5f\n", mapProb)
	fmt.Printf("Forward P(O):   %.5f\n", math.Exp(logProb))
	fmt.Printf("StepMAP[End]:   %.5f\n", nextBelief[1])
	// Output:
	// MAP likelihood: 0.01344
	// Forward P(O):   0.03361
	// StepMAP[End]:   0.01344
}

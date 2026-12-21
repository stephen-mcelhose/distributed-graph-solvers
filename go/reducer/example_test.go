package reducer_test

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

func ExampleStateReducer_ReduceToCapturingStates() {
	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}

	// Sparse 4-node equilibrium graph where boundary nodes 1 and 2 have no
	// direct edge, but interact indirectly through internal node 3.
	systemGraph := graph.SystemGraph{
		DatasetID:       "sparse_fillin_demo",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []graph.Edge{
			{SourceNode: 1, TargetNode: 1, Weight: 4},
			{SourceNode: 2, TargetNode: 2, Weight: 4},
			{SourceNode: 3, TargetNode: 3, Weight: 2},
			{SourceNode: 4, TargetNode: 4, Weight: 2},
			{SourceNode: 1, TargetNode: 3, Weight: -1},
			{SourceNode: 3, TargetNode: 1, Weight: -1},
			{SourceNode: 2, TargetNode: 3, Weight: -1},
			{SourceNode: 3, TargetNode: 2, Weight: -1},
		},
	}

	operator, err := stateReducer.ReduceToCapturingStates(context.Background(), systemGraph)
	if err != nil {
		panic(err)
	}

	diag, _ := operator.At(1, 1)
	fillIn, _ := operator.At(1, 2)
	fmt.Printf("S[1,1]=%.1f S[1,2]=%.1f passes=%d\n", diag, fillIn, operator.EliminationPasses)
	// Output:
	// S[1,1]=3.5 S[1,2]=-0.5 passes=1
}

func ExampleStateReducer_ReduceAcrossSubdomains() {
	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}

	// Two independent internal subdomains ("west" = {3}, "east" = {4})
	// separated strictly by Capturing States {1, 2}.
	systemGraph := graph.SystemGraph{
		DatasetID:       "scatter_gather_demo",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{1, 2},
		Subdomains: map[graph.NodeID]graph.SubdomainID{
			3: "west",
			4: "east",
		},
		Edges: []graph.Edge{
			{SourceNode: 1, TargetNode: 1, Weight: 4},
			{SourceNode: 2, TargetNode: 2, Weight: 4},
			{SourceNode: 3, TargetNode: 3, Weight: 2},
			{SourceNode: 4, TargetNode: 4, Weight: 2},
			{SourceNode: 1, TargetNode: 3, Weight: -1},
			{SourceNode: 3, TargetNode: 1, Weight: -1},
			{SourceNode: 2, TargetNode: 4, Weight: -1},
			{SourceNode: 4, TargetNode: 2, Weight: -1},
		},
	}

	operator, err := stateReducer.ReduceAcrossSubdomains(context.Background(), systemGraph)
	if err != nil {
		panic(err)
	}

	s11, _ := operator.At(1, 1)
	s22, _ := operator.At(2, 2)
	fmt.Printf("S[1,1]=%.1f S[2,2]=%.1f\n", s11, s22)
	// Output:
	// S[1,1]=3.5 S[2,2]=3.5
}

func ExampleConditionOnBoundarySurvival() {
	leaky := graph.BoundaryOperator{
		DatasetID:       "leaky_markov",
		OperatorFamily:  graph.OperatorFamilyMarkovTransition,
		CapturingStates: graph.CapturingStates{1, 2},
		Values: [][]float64{
			{0.4, 0.4}, // 20% probability leaked out before returning to X
			{0.0, 0.8},
		},
	}

	conditioned, err := reducer.ConditionOnBoundarySurvival(leaky)
	if err != nil {
		panic(err)
	}

	p11, _ := conditioned.At(1, 1)
	p12, _ := conditioned.At(1, 2)
	fmt.Printf("P[1->1|survive]=%.1f P[1->2|survive]=%.1f\n", p11, p12)
	// Output:
	// P[1->1|survive]=0.5 P[1->2|survive]=0.5
}

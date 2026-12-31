package factor_test

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/factor"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// Example_kollerFriedmanChain reproduces a chain Bayesian network variable
// elimination A -> B -> C -> D in the style of Daphne Koller and Nir Friedman,
// "Probabilistic Graphical Models: Principles and Techniques" (Chapter 9).
//
// Each binary variable has two state nodes (0 and 1). Eliminating interior
// variables B and C yields the exact marginal transition table P(D | A):
//
//	P(B=0|A=0)=0.8, P(B=1|A=0)=0.2
//	P(C=0|B=0)=0.7, P(C=1|B=0)=0.3; P(C=0|B=1)=0.4, P(C=1|B=1)=0.6
//	P(D=0|C=0)=0.9, P(D=1|C=0)=0.1; P(D=0|C=1)=0.2, P(D=1|C=1)=0.8
//
// Marginalizing out B and C gives P(D=0 | A=0) = 0.648, P(D=1 | A=0) = 0.352.
func Example_kollerFriedmanChain() {
	const (
		a0 graph.NodeID = 0
		d0 graph.NodeID = 2
		d1 graph.NodeID = 3
		b0 graph.NodeID = 10
		b1 graph.NodeID = 11
		c0 graph.NodeID = 20
		c1 graph.NodeID = 21
	)

	fg := factor.FactorGraph{
		SeparatorStates: graph.CapturingStates{a0, d0, d1},
		Potentials: []factor.Potential{
			{From: a0, To: b0, Value: 0.8}, {From: a0, To: b1, Value: 0.2},
			{From: b0, To: c0, Value: 0.7}, {From: b0, To: c1, Value: 0.3},
			{From: b1, To: c0, Value: 0.4}, {From: b1, To: c1, Value: 0.6},
			{From: c0, To: d0, Value: 0.9}, {From: c0, To: d1, Value: 0.1},
			{From: c1, To: d0, Value: 0.2}, {From: c1, To: d1, Value: 0.8},
		},
	}

	m, err := factor.MarginalizeInterior(context.Background(), fg)
	if err != nil {
		panic(err)
	}
	pD0, _ := m.At(a0, d0)
	pD1, _ := m.At(a0, d1)

	fmt.Printf("P(D=0 | A=0) = %.3f\n", pD0)
	fmt.Printf("P(D=1 | A=0) = %.3f\n", pD1)
	// Output:
	// P(D=0 | A=0) = 0.648
	// P(D=1 | A=0) = 0.352
}

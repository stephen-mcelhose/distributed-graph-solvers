package kron_test

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/kron"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// Example_doerflerBulloThreeBus reproduces the canonical 3-bus electrical
// network Kron reduction from Florian Dörfler and Francesco Bullo,
// "Kron Reduction of Graphs with Applications to Electrical Networks" (2013):
//
//   - Boundary buses (alpha): {1, 2}
//   - Eliminated passive interior load bus (beta): {3} (I_3 = 0)
//   - Line admittances: y_12 = 1, y_13 = 2, y_23 = 3
//
// Eliminating bus 3 yields the exact 2x2 Laplacian Y_red = [[2.2, -2.2], [-2.2, 2.2]],
// synthesizing an equivalent direct line admittance of 1 + (2*3)/(2+3) = 2.2 S.
func Example_doerflerBulloThreeBus() {
	grid := kron.Grid{
		BoundaryBuses: graph.CapturingStates{1, 2},
		Lines: []kron.Line{
			{From: 1, To: 2, Admittance: 1.0},
			{From: 1, To: 3, Admittance: 2.0},
			{From: 2, To: 3, Admittance: 3.0},
		},
	}

	circuit, err := kron.ReduceGrid(context.Background(), grid, reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}
	y11, _ := circuit.At(1, 1)
	y12, _ := circuit.At(1, 2)
	eff, _ := circuit.EffectiveAdmittance(1, 2)

	fmt.Printf("Y_red[1,1]: %.1f, Y_red[1,2]: %.1f\n", y11, y12)
	fmt.Printf("Effective admittance (1 <-> 2): %.1f S\n", eff)
	// Output:
	// Y_red[1,1]: 2.2, Y_red[1,2]: -2.2
	// Effective admittance (1 <-> 2): 2.2 S
}

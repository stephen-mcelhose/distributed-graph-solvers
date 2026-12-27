package routing_test

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// Example_kuroseRossNetwork reproduces the classic 6-router network (u, v, w, x, y, z)
// from James F. Kurose and Keith W. Ross, "Computer Networking: A Top-Down Approach"
// (Chapter 5, Dijkstra's Link-State Routing Algorithm).
//
// Treating {u, z} as observable ingress/egress border routers (CapturingStates) and
// eliminating all four interior transit routers {v, w, x, y} produces:
//   - Shortest-path latency (TropicalMinPlus):  u -> z = 4 (via u-x-y-z)
//   - Widest-path bandwidth (Bottleneck):       u -> z = 5 (via u-w-z, avoiding the 1-unit u-x bottleneck)
//   - Lowest-cost, fewest-hops (Lexicographic): u -> z = (cost 4, 3 hops)
func Example_kuroseRossNetwork() {
	const (
		u graph.NodeID = 1
		v graph.NodeID = 2
		w graph.NodeID = 3
		x graph.NodeID = 4
		y graph.NodeID = 5
		z graph.NodeID = 6
	)

	undirected := func(a, b graph.NodeID, weight float64) []routing.Link {
		return []routing.Link{
			{Source: a, Target: b, Weight: weight},
			{Source: b, Target: a, Weight: weight},
		}
	}

	var links []routing.Link
	for _, pair := range []struct {
		a, b graph.NodeID
		cost float64
	}{
		{u, v, 2}, {u, x, 1}, {u, w, 5},
		{v, x, 2}, {v, w, 3},
		{x, y, 1}, {w, y, 1},
		{w, z, 5}, {y, z, 2},
	} {
		links = append(links, undirected(pair.a, pair.b, pair.cost)...)
	}

	topology := routing.Topology{
		BoundaryRouters: graph.CapturingStates{u, z},
		Links:           links,
	}

	shortest, err := routing.ReduceShortestPaths(context.Background(), topology)
	if err != nil {
		panic(err)
	}
	widest, err := routing.ReduceWidestPaths(context.Background(), topology)
	if err != nil {
		panic(err)
	}
	costHop, err := routing.ReduceLowestCostFewestHops(context.Background(), topology)
	if err != nil {
		panic(err)
	}

	dUZ, _ := shortest.At(u, z)
	capUZ, _ := widest.At(u, z)
	chUZ, _ := costHop.At(u, z)

	fmt.Printf("Shortest u->z: %.0f\n", dUZ)
	fmt.Printf("Widest u->z: %.0f\n", capUZ)
	fmt.Printf("Cost/Hops u->z: (%.0f, %.0f)\n", chUZ.Cost, chUZ.Hops)
	// Output:
	// Shortest u->z: 4
	// Widest u->z: 5
	// Cost/Hops u->z: (4, 3)
}

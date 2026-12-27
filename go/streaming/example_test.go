package streaming_test

import (
	"context"
	"fmt"
	"sync"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/streaming"
)

// Example_concurrentDriver demonstrates how a thin concurrent driver wraps
// SubdomainWorker and BoundaryCoordinator over a plain Go channel.
//
// Two isolated regional workers ("us-east" and "eu-west") process live latency
// updates concurrently without talking to each other; each emits a compact M x M
// SubdomainDelta onto a channel, and the coordinator merges them into a live
// shortest-path boundary operator between Ingress (1) and Egress (2).
// To run across machines (Issue #24), swap the Go channel for HTTP/gRPC/NATS
// with zero changes to SubdomainWorker or BoundaryCoordinator.
func Example_concurrentDriver() {
	const (
		ingress graph.NodeID = 1
		egress  graph.NodeID = 2
		usMid   graph.NodeID = 10
		euMid   graph.NodeID = 20
	)
	ctx := context.Background()
	caps := graph.CapturingStates{ingress, egress}
	shortestPath := semiring.TropicalMinPlus{}
	guard := reducer.TropicalMinPlusGuard()

	usWorker, err := streaming.NewSubdomainWorker("us-east", shortestPath, guard, caps)
	if err != nil {
		panic(err)
	}
	euWorker, err := streaming.NewSubdomainWorker("eu-west", shortestPath, guard, caps)
	if err != nil {
		panic(err)
	}
	coord, err := streaming.NewBoundaryCoordinator(shortestPath, caps)
	if err != nil {
		panic(err)
	}

	// Thin concurrent driver: workers push compact deltas onto a plain Go channel.
	deltas := make(chan streaming.SubdomainDelta[float64], 8)
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		// Initial us-east route: Ingress --(12ms)--> usMid --(8ms)--> Egress = 20ms.
		d1, err := usWorker.Ingest(ctx,
			streaming.EdgeUpdate[float64]{SourceNode: ingress, TargetNode: usMid, Weight: 12},
			streaming.EdgeUpdate[float64]{SourceNode: usMid, TargetNode: egress, Weight: 8},
		)
		if err != nil {
			panic(err)
		}
		deltas <- d1
		// Live latency spike in us-east: 12ms -> 30ms (route becomes 38ms).
		d2, err := usWorker.Ingest(ctx,
			streaming.EdgeUpdate[float64]{SourceNode: ingress, TargetNode: usMid, Weight: 30},
		)
		if err != nil {
			panic(err)
		}
		deltas <- d2
	}()

	go func() {
		defer wg.Done()
		// eu-west route: Ingress --(15ms)--> euMid --(10ms)--> Egress = 25ms.
		d, err := euWorker.Ingest(ctx,
			streaming.EdgeUpdate[float64]{SourceNode: ingress, TargetNode: euMid, Weight: 15},
			streaming.EdgeUpdate[float64]{SourceNode: euMid, TargetNode: egress, Weight: 10},
		)
		if err != nil {
			panic(err)
		}
		deltas <- d
	}()

	go func() {
		wg.Wait()
		close(deltas)
	}()

	for delta := range deltas {
		if _, err := coord.ApplyDelta(delta); err != nil {
			panic(err)
		}
	}

	// Final shortest path Ingress -> Egress is min(us-east=38ms, eu-west=25ms) = 25ms.
	snap := coord.Snapshot()
	fmt.Printf("shortest Ingress->Egress latency: %.0f ms\n", snap.Values[0][1])
	// Output:
	// shortest Ingress->Egress latency: 25 ms
}

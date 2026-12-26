package streaming_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/streaming"
)

// BenchmarkStreamingUpdate_vs_BatchReduce verifies Claim C-17:
// Updating 1 active subdomain (N_k = 60, M = 12) inside a K = 8 subdomain system
// (N_total = 492) vs. full batch ReduceSemiringAcrossSubdomains over all 8 subdomains.
func BenchmarkStreamingUpdate_vs_BatchReduce(b *testing.B) {
	const (
		m           = 12
		kSubs       = 8
		nodesPerSub = 60
	)
	ctx := context.Background()

	caps := make(graph.CapturingStates, m)
	for i := range m {
		caps[i] = graph.NodeID(i + 1)
	}

	subMap := make(map[graph.NodeID]graph.SubdomainID, kSubs*nodesPerSub)
	var allEdges []reducer.SemiringEdge[float64]
	perSubUpdates := make([][]streaming.EdgeUpdate[float64], kSubs)

	nextID := graph.NodeID(m + 1)
	for s := range kSubs {
		subID := graph.SubdomainID(fmt.Sprintf("sub-%d", s))
		first := nextID
		for local := range nodesPerSub {
			u := first + graph.NodeID(local)
			subMap[u] = subID
			nextID++

			// Sparse chain + ring + boundary couplings (strictly convergent).
			v := first + graph.NodeID((local+1)%nodesPerSub)
			e := reducer.SemiringEdge[float64]{SourceNode: u, TargetNode: v, Weight: 0.15}
			allEdges = append(allEdges, e)
			perSubUpdates[s] = append(perSubUpdates[s], streaming.EdgeUpdate[float64]{
				SourceNode: e.SourceNode, TargetNode: e.TargetNode, Weight: e.Weight,
			})

			if local < m {
				inE := reducer.SemiringEdge[float64]{SourceNode: caps[local], TargetNode: u, Weight: 0.1}
				outE := reducer.SemiringEdge[float64]{SourceNode: u, TargetNode: caps[(local+1)%m], Weight: 0.1}
				allEdges = append(allEdges, inE, outE)
				perSubUpdates[s] = append(perSubUpdates[s],
					streaming.EdgeUpdate[float64]{SourceNode: inE.SourceNode, TargetNode: inE.TargetNode, Weight: inE.Weight},
					streaming.EdgeUpdate[float64]{SourceNode: outE.SourceNode, TargetNode: outE.TargetNode, Weight: outE.Weight},
				)
			}
		}
	}

	// Setup streaming coordinator + 8 pre-warmed workers.
	coord, err := streaming.NewBoundaryCoordinator(streaming.CoordinatorConfig[float64]{
		Semiring:        semiring.LinearField{},
		CapturingStates: caps,
		ResumInterval:   256,
	})
	if err != nil {
		b.Fatal(err)
	}
	workers := make([]*streaming.SubdomainWorker[float64], kSubs)
	for s := range kSubs {
		w, err := streaming.NewSubdomainWorker(streaming.WorkerConfig[float64]{
			SubdomainID:     graph.SubdomainID(fmt.Sprintf("sub-%d", s)),
			Semiring:        semiring.LinearField{},
			Guard:           reducer.SumProductGuard(),
			CapturingStates: caps,
			NodeSubdomains:  subMap,
		})
		if err != nil {
			b.Fatal(err)
		}
		d, err := w.IngestBatch(ctx, perSubUpdates[s])
		if err != nil {
			b.Fatal(err)
		}
		if _, err := coord.ApplyDelta(d); err != nil {
			b.Fatal(err)
		}
		workers[s] = w
	}

	fullGraph := reducer.SemiringGraph[float64]{
		CapturingStates: caps,
		Edges:           allEdges,
		Subdomains:      subMap,
	}

	b.Run("StreamingSingleSubdomainUpdate", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			wt := 0.10 + float64(i%10)*0.005
			d, err := workers[0].Ingest(ctx, streaming.EdgeUpdate[float64]{
				SourceNode: caps[0],
				TargetNode: graph.NodeID(m + 1),
				Weight:     wt,
			})
			if err != nil {
				b.Fatal(err)
			}
			if _, err := coord.ApplyDelta(d); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("BatchReduceAcrossAll8Subdomains", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(
				ctx, semiring.LinearField{}, fullGraph, reducer.SumProductGuard(),
			); err != nil {
				b.Fatal(err)
			}
		}
	})
}

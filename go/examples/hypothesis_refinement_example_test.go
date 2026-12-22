package examples_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// arborHypothesisEvent mirrors a node record from an Arbor hypothesis-tree
// refinement run (events.jsonl, BrowseComp case study, https://ruc-nlpir.github.io/Arbor/):
// forward refinement from parent + backpropagated score/evidence/verdict to ancestors.
type arborHypothesisEvent struct {
	NodeID   string  `json:"node_id"`
	ParentID string  `json:"parent_id"`
	Branch   string  `json:"branch"`
	Score    float64 `json:"score"`
	Status   string  `json:"status"` // "explored", "pruned", "merged"
	Insight  string  `json:"insight"`
}

// Example_arborHypothesisBackpropReduction demonstrates the seam from Arbor
// hypothesis-tree refinement logs (with evidence backpropagation from successful
// leaves back to anchor hypotheses) into equilibrium_linear_schur +
// StateReducer.ReduceAcrossSubdomains.
//
// Why this is NOT a tree:
//   - Forward refinement expands ROOT -> branch nodes -> leaf experiments, while
//     successful leaves ("merged" / positive-gain "explored") backpropagate
//     evidence upward to the shared frontier, forming bidirectional couplings.
//
// Why X vs Y (parallel subdomains):
//   - Capturing States X = {ROOT, MERGED_FRONTIER}: the baseline and winning
//     merged frontier that all research branches attach to.
//   - Internal Subdomains Y_1 = branch_rebuttal, Y_2 = branch_judge: independent
//     parallel research branches with zero cross-branch backdoor edges.
//
// OperatorFamily = equilibrium_linear_schur (SPD screened Laplacian L + eps*I):
//   - ReduceAcrossSubdomains eliminates both branches in parallel and returns
//     the exact effective coupling (-S[ROOT, MERGED_FRONTIER]) summarizing how
//     strongly backpropagated branch evidence supports moving from ROOT to frontier.
func Example_arborHypothesisBackpropReduction() {
	// Adapted from Arbor's BrowseComp case study (baseline ROOT = 50.0%):
	const rawEventsJSONL = `
{"node_id":"2",  "parent_id":"ROOT","branch":"branch_rebuttal","score":52.5,"status":"explored","insight":"devil's-advocate rebuttal improves precision"}
{"node_id":"1",  "parent_id":"ROOT","branch":"branch_rebuttal","score":42.5,"status":"pruned",  "insight":"constraint table hurts recall"}
{"node_id":"5",  "parent_id":"ROOT","branch":"branch_judge",   "score":55.0,"status":"explored","insight":"4 trajectories + selecting judge beats baseline"}
{"node_id":"5.1","parent_id":"5",   "branch":"branch_judge",   "score":47.5,"status":"pruned",  "insight":"persona styling adds noise"}
{"node_id":"5.2","parent_id":"5",   "branch":"branch_judge",   "score":57.5,"status":"explored","insight":"8-call judge search budget lifts accuracy"}
{"node_id":"5.4","parent_id":"5",   "branch":"branch_judge",   "score":62.5,"status":"merged",  "insight":"20-step judge search beyond candidate set wins"}
`

	events := parseArborEventsJSONL(rawEventsJSONL)
	systemGraph, rootID, frontierID := buildBackpropEquilibriumGraph(events)

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}

	// Parallel subdomain scatter-gather across branch_rebuttal and branch_judge.
	boundary, err := stateReducer.ReduceAcrossSubdomains(context.Background(), systemGraph)
	if err != nil {
		panic(err)
	}

	// Off-diagonal of a reduced Laplacian Schur complement is negative; its
	// negation is the effective conductance coupling ROOT <-> MERGED_FRONTIER.
	offDiag, _ := boundary.At(rootID, frontierID)
	effectiveCoupling := -offDiag

	fmt.Printf("ROOT <-> MERGED_FRONTIER effective backprop coupling = %.4f (parallel_passes=%d)\n",
		effectiveCoupling, boundary.EliminationPasses)
	// Output:
	// ROOT <-> MERGED_FRONTIER effective backprop coupling = 0.5118 (parallel_passes=3)
}

func parseArborEventsJSONL(raw string) []arborHypothesisEvent {
	var events []arborHypothesisEvent
	for line := range strings.SplitSeq(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var ev arborHypothesisEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			panic(err)
		}
		events = append(events, ev)
	}
	return events
}

// buildBackpropEquilibriumGraph maps Arbor forward-refinement and upward-evidence
// backpropagation records into an SPD screened Laplacian (L + eps*I) with
// vertex-separated branch subdomains.
func buildBackpropEquilibriumGraph(
	events []arborHypothesisEvent,
) (graph.SystemGraph, graph.NodeID, graph.NodeID) {
	const (
		rootID     graph.NodeID = 1
		frontierID graph.NodeID = 2
		ridgeEps                = 0.05
	)

	nodeIDByName := map[string]graph.NodeID{
		"ROOT":            rootID,
		"MERGED_FRONTIER": frontierID,
	}
	subdomains := make(map[graph.NodeID]graph.SubdomainID, len(events))
	for i, ev := range events {
		id := graph.NodeID(10 + i)
		nodeIDByName[ev.NodeID] = id
		subdomains[id] = graph.SubdomainID(ev.Branch)
	}

	// Accumulate symmetric conductances w_ij > 0 into screened Laplacian L + eps*I.
	diag := map[graph.NodeID]float64{
		rootID:     ridgeEps,
		frontierID: ridgeEps,
	}
	var edges []graph.Edge
	addCoupling := func(u, v graph.NodeID, weight float64) {
		edges = append(edges,
			graph.Edge{SourceNode: u, TargetNode: v, Weight: -weight},
			graph.Edge{SourceNode: v, TargetNode: u, Weight: -weight},
		)
		diag[u] += weight
		diag[v] += weight
	}

	for _, ev := range events {
		childID := nodeIDByName[ev.NodeID]
		parentID := nodeIDByName[ev.ParentID]
		diag[childID] += ridgeEps

		// Bidirectional refinement coupling between parent and child hypothesis.
		conductance := max(0.05, ev.Score/100.0)
		addCoupling(parentID, childID, conductance)

		// Winning / positive-gain leaves backpropagate evidence to MERGED_FRONTIER.
		if ev.Status == "merged" || (ev.Status == "explored" && ev.Score > 50.0) {
			gainWeight := (ev.Score - 50.0) / 10.0
			addCoupling(childID, frontierID, gainWeight)
		}
	}

	for nodeID, d := range diag {
		edges = append(edges, graph.Edge{SourceNode: nodeID, TargetNode: nodeID, Weight: d})
	}

	systemGraph := graph.SystemGraph{
		DatasetID:       "arbor_browsecomp_backprop",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{rootID, frontierID},
		Subdomains:      subdomains,
		Edges:           edges,
	}
	return systemGraph, rootID, frontierID
}

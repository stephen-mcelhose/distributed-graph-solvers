package examples_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// arborTransitionLog mirrors empirical search-trajectory transitions recorded in
// an Arbor hypothesis-tree refinement run (events.jsonl, BrowseComp case study,
// https://ruc-nlpir.github.io/Arbor/): forward child selections, revisions back
// to sibling/parent ideas after feedback, and terminal MERGED / PRUNED verdicts.
type arborTransitionLog struct {
	Branch string  `json:"branch"`
	From   string  `json:"from"`
	To     string  `json:"to"`
	Visits float64 `json:"visits"`
}

// Example_arborHypothesisBackpropReduction demonstrates the seam from Arbor
// hypothesis-tree search & backpropagation trajectories into markov_absorbing +
// StateReducer.ReduceAcrossSubdomains.
//
// Why X vs Y (parallel research branches):
//   - Capturing States X = {branch_rebuttal, branch_judge, MERGED, PRUNED}:
//     the branch roots we allocate compute budget to, plus terminal outcomes.
//   - Internal Subdomains Y_1 = branch_rebuttal, Y_2 = branch_judge: intermediate
//     experiments & revision loops collapsed in parallel with zero cross-branch edges.
//
// Actionable research decision:
//   - Exact absorption probabilities P(MERGED | branch_k) directly compare each
//     research branch's empirical yield so the coordinator allocates the next
//     exploration budget to the higher-yield branch.
func Example_arborHypothesisBackpropReduction() {
	// Empirical trajectory counts from two parallel Arbor research branches
	// (including revise/backpropagate transitions from explored children back to
	// parent hypotheses when insights suggest a deeper follow-up experiment):
	const rawTrajectoryJSONL = `
{"branch":"branch_rebuttal","from":"branch_rebuttal","to":"1_table",       "visits":2}
{"branch":"branch_rebuttal","from":"branch_rebuttal","to":"2_rebuttal",    "visits":2}
{"branch":"branch_rebuttal","from":"1_table",        "to":"PRUNED",        "visits":2}
{"branch":"branch_rebuttal","from":"2_rebuttal",     "to":"MERGED",        "visits":1}
{"branch":"branch_rebuttal","from":"2_rebuttal",     "to":"PRUNED",        "visits":1}
{"branch":"branch_judge",   "from":"branch_judge",   "to":"5_four_traj",   "visits":4}
{"branch":"branch_judge",   "from":"5_four_traj",    "to":"5.1_persona",   "visits":1}
{"branch":"branch_judge",   "from":"5_four_traj",    "to":"5.2_judge_8",   "visits":1}
{"branch":"branch_judge",   "from":"5_four_traj",    "to":"5.4_judge_20",  "visits":2}
{"branch":"branch_judge",   "from":"5.1_persona",    "to":"PRUNED",        "visits":1}
{"branch":"branch_judge",   "from":"5.2_judge_8",    "to":"5_four_traj",   "visits":1}
{"branch":"branch_judge",   "from":"5.4_judge_20",   "to":"MERGED",        "visits":2}
`

	systemGraph, ids := buildArborMarkovGraph(parseArborTrajectoryJSONL(rawTrajectoryJSONL))

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}

	// Parallel subdomain elimination across branch_rebuttal and branch_judge.
	boundary, err := stateReducer.ReduceAcrossSubdomains(context.Background(), systemGraph)
	if err != nil {
		panic(err)
	}

	pRebuttalMerge, _ := boundary.At(ids["branch_rebuttal"], ids["MERGED"])
	pJudgeMerge, _ := boundary.At(ids["branch_judge"], ids["MERGED"])

	winner := "branch_rebuttal"
	if pJudgeMerge > pRebuttalMerge {
		winner = "branch_judge"
	}
	fmt.Printf("P(MERGED|branch_rebuttal)=%.2f P(MERGED|branch_judge)=%.2f -> allocate_next_budget=%s\n",
		pRebuttalMerge, pJudgeMerge, winner)
	// Output:
	// P(MERGED|branch_rebuttal)=0.25 P(MERGED|branch_judge)=0.67 -> allocate_next_budget=branch_judge
}

func parseArborTrajectoryJSONL(raw string) []arborTransitionLog {
	var logs []arborTransitionLog
	for line := range strings.SplitSeq(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var entry arborTransitionLog
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			panic(err)
		}
		logs = append(logs, entry)
	}
	return logs
}

func buildArborMarkovGraph(logs []arborTransitionLog) (graph.SystemGraph, map[string]graph.NodeID) {
	ids := map[string]graph.NodeID{
		"branch_rebuttal": 1,
		"branch_judge":    2,
		"MERGED":          3,
		"PRUNED":          4,
	}
	capturing := graph.CapturingStates{1, 2, 3, 4}
	capturingSet := map[string]bool{
		"branch_rebuttal": true,
		"branch_judge":    true,
		"MERGED":          true,
		"PRUNED":          true,
	}

	nextID := graph.NodeID(10)
	subdomains := make(map[graph.NodeID]graph.SubdomainID)
	intern := func(name, branch string) graph.NodeID {
		if id, ok := ids[name]; ok {
			return id
		}
		id := nextID
		nextID++
		ids[name] = id
		if !capturingSet[name] {
			subdomains[id] = graph.SubdomainID(branch)
		}
		return id
	}

	rowTotals := make(map[graph.NodeID]float64)
	type weightedEdge struct {
		src, dst graph.NodeID
		visits   float64
	}
	rawEdges := make([]weightedEdge, 0, len(logs))
	for _, entry := range logs {
		srcID := intern(entry.From, entry.Branch)
		dstID := intern(entry.To, entry.Branch)
		rowTotals[srcID] += entry.Visits
		rawEdges = append(rawEdges, weightedEdge{src: srcID, dst: dstID, visits: entry.Visits})
	}

	edges := make([]graph.Edge, 0, len(rawEdges))
	for _, edge := range rawEdges {
		edges = append(edges, graph.Edge{
			SourceNode: edge.src,
			TargetNode: edge.dst,
			Weight:     edge.visits / rowTotals[edge.src],
		})
	}

	return graph.SystemGraph{
		DatasetID:       "arbor_browsecomp_markov",
		OperatorFamily:  graph.OperatorFamilyMarkovTransition,
		CapturingStates: capturing,
		Subdomains:      subdomains,
		Edges:           edges,
	}, ids
}

//go:build js && wasm

// Package main compiles the real distributed-graph-solvers Go engine into a
// browser-callable WebAssembly module for the interactive learning companion.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"syscall/js"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/agent"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/kron"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

type foldEdgeInput struct {
	From   int     `json:"from"`
	To     int     `json:"to"`
	Weight float64 `json:"weight"`
	Prob   float64 `json:"prob"`
	Active bool    `json:"active"`
}

type foldRequest struct {
	Meter           string            `json:"meter"` // "fastest", "widest", "reachable", "probability"
	CapturingStates []int             `json:"capturingStates"`
	Edges           []foldEdgeInput   `json:"edges"`
	Subdomains      map[string]string `json:"subdomains,omitempty"`
}

type traceEdgeOut struct {
	From   int    `json:"from"`
	To     int    `json:"to"`
	Weight string `json:"weight"`
}

type traceStepOut struct {
	Pass        int            `json:"pass"`
	PivotNodes  []int          `json:"pivotNodes"`
	ActiveNodes []int          `json:"activeNodes"`
	Edges       []traceEdgeOut `json:"edges"`
}

type foldResponse struct {
	OK                bool           `json:"ok"`
	Error             string         `json:"error,omitempty"`
	Meter             string         `json:"meter"`
	CapturingStates   []int          `json:"capturingStates"`
	Values            [][]string     `json:"values,omitempty"`
	EliminationPasses int            `json:"eliminationPasses"`
	Steps             []traceStepOut `json:"steps,omitempty"`
}

func formatFloat(v float64) string {
	if math.IsNaN(v) {
		return "NaN"
	}
	if math.IsInf(v, 1) {
		return "+Inf"
	}
	if math.IsInf(v, -1) {
		return "-Inf"
	}
	return fmt.Sprintf("%.4g", v)
}

func toIntSlice(nodes []graph.NodeID) []int {
	if nodes == nil {
		return nil
	}
	out := make([]int, len(nodes))
	for i, id := range nodes {
		out[i] = int(id)
	}
	return out
}

func convertFloatSteps(steps []reducer.EliminationStep[float64]) []traceStepOut {
	out := make([]traceStepOut, len(steps))
	for i, s := range steps {
		edges := make([]traceEdgeOut, len(s.Edges))
		for j, e := range s.Edges {
			edges[j] = traceEdgeOut{
				From:   int(e.SourceNode),
				To:     int(e.TargetNode),
				Weight: formatFloat(e.Weight),
			}
		}
		out[i] = traceStepOut{
			Pass:        s.Pass,
			PivotNodes:  toIntSlice(s.PivotNodes),
			ActiveNodes: toIntSlice(s.ActiveNodes),
			Edges:       edges,
		}
	}
	return out
}

func convertBoolSteps(steps []reducer.EliminationStep[bool]) []traceStepOut {
	out := make([]traceStepOut, len(steps))
	for i, s := range steps {
		edges := make([]traceEdgeOut, len(s.Edges))
		for j, e := range s.Edges {
			w := "NO"
			if e.Weight {
				w = "YES"
			}
			edges[j] = traceEdgeOut{From: int(e.SourceNode), To: int(e.TargetNode), Weight: w}
		}
		out[i] = traceStepOut{
			Pass:        s.Pass,
			PivotNodes:  toIntSlice(s.PivotNodes),
			ActiveNodes: toIntSlice(s.ActiveNodes),
			Edges:       edges,
		}
	}
	return out
}

func formatExpectedEdge(v semiring.SecondOrderExpectationValue) string {
	p := v.Probability()
	if p == 0 {
		return "no path"
	}
	mean := v.MeanFirst()
	sd := math.Sqrt(v.Variance())
	if sd > 0.05 {
		return fmt.Sprintf("%.1fms (σ=%.1f)", mean, sd)
	}
	return fmt.Sprintf("%.1fms (p=%.2g)", mean, p)
}

func convertExpectedSteps(steps []reducer.EliminationStep[semiring.SecondOrderExpectationValue]) []traceStepOut {
	out := make([]traceStepOut, len(steps))
	for i, s := range steps {
		edges := make([]traceEdgeOut, len(s.Edges))
		for j, e := range s.Edges {
			edges[j] = traceEdgeOut{
				From:   int(e.SourceNode),
				To:     int(e.TargetNode),
				Weight: formatExpectedEdge(e.Weight),
			}
		}
		out[i] = traceStepOut{
			Pass:        s.Pass,
			PivotNodes:  toIntSlice(s.PivotNodes),
			ActiveNodes: toIntSlice(s.ActiveNodes),
			Edges:       edges,
		}
	}
	return out
}

func traceFold(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return marshalJSON(foldResponse{OK: false, Error: "missing JSON request argument"})
	}
	var req foldRequest
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		return marshalJSON(foldResponse{OK: false, Error: fmt.Sprintf("invalid JSON: %v", err)})
	}

	caps := make(graph.CapturingStates, len(req.CapturingStates))
	for i, id := range req.CapturingStates {
		caps[i] = graph.NodeID(id)
	}
	ctx := context.Background()

	switch req.Meter {
	case "fastest", "widest", "probability":
		edges := make([]reducer.SemiringEdge[float64], 0, len(req.Edges))
		for _, e := range req.Edges {
			edges = append(edges, reducer.SemiringEdge[float64]{
				SourceNode: graph.NodeID(e.From),
				TargetNode: graph.NodeID(e.To),
				Weight:     e.Weight,
			})
		}
		var rig semiring.Semiring[float64]
		var guard reducer.SemiringGuard[float64]
		switch req.Meter {
		case "fastest":
			rig = semiring.TropicalMinPlus{}
			guard = reducer.TropicalMinPlusGuard()
		case "widest":
			rig = semiring.Bottleneck{}
		case "probability":
			rig = semiring.SumProduct{}
			guard = reducer.SumProductGuard()
		}
		res, steps, err := reducer.ReduceSemiringWithTrace(
			ctx, rig,
			reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: edges},
			guard,
		)
		if err != nil {
			return marshalJSON(foldResponse{OK: false, Meter: req.Meter, Error: err.Error()})
		}
		resp := floatResult(req, res)
		resp.Steps = convertFloatSteps(steps)
		return marshalJSON(resp)

	case "reachable":
		edges := make([]reducer.SemiringEdge[bool], 0, len(req.Edges))
		for _, e := range req.Edges {
			if e.Active || e.Weight > 0 {
				edges = append(edges, reducer.SemiringEdge[bool]{
					SourceNode: graph.NodeID(e.From),
					TargetNode: graph.NodeID(e.To),
					Weight:     true,
				})
			}
		}
		res, steps, err := reducer.ReduceSemiringWithTrace(
			ctx, semiring.Boolean{},
			reducer.SemiringGraph[bool]{CapturingStates: caps, Edges: edges},
			reducer.SemiringGuard[bool]{},
		)
		if err != nil {
			return marshalJSON(foldResponse{OK: false, Meter: req.Meter, Error: err.Error()})
		}
		vals := make([][]string, len(res.Values))
		for i, row := range res.Values {
			vals[i] = make([]string, len(row))
			for j, v := range row {
				if v {
					vals[i][j] = "YES"
				} else {
					vals[i][j] = "NO"
				}
			}
		}
		return marshalJSON(foldResponse{
			OK:                true,
			Meter:             req.Meter,
			CapturingStates:   req.CapturingStates,
			Values:            vals,
			EliminationPasses: res.EliminationPasses,
			Steps:             convertBoolSteps(steps),
		})

	case "expected":
		edges := make([]reducer.SemiringEdge[semiring.SecondOrderExpectationValue], 0, len(req.Edges))
		for _, e := range req.Edges {
			edges = append(edges, reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
				SourceNode: graph.NodeID(e.From),
				TargetNode: graph.NodeID(e.To),
				Weight:     semiring.NewSecondOrderEdge(e.Prob, e.Weight, e.Weight),
			})
		}
		res, steps, err := reducer.ReduceSemiringWithTrace(
			ctx, semiring.SecondOrderExpectation{},
			reducer.SemiringGraph[semiring.SecondOrderExpectationValue]{CapturingStates: caps, Edges: edges},
			reducer.SecondOrderExpectationGuard(),
		)
		if err != nil {
			return marshalJSON(foldResponse{OK: false, Meter: req.Meter, Error: err.Error()})
		}
		vals := make([][]string, len(res.Values))
		for i, row := range res.Values {
			vals[i] = make([]string, len(row))
			for j, v := range row {
				if v.Probability() == 0 {
					vals[i][j] = "no path"
				} else {
					vals[i][j] = fmt.Sprintf("%.1f ms avg (spread %.1f ms)", v.MeanFirst(), math.Sqrt(v.Variance()))
				}
			}
		}
		return marshalJSON(foldResponse{
			OK:                true,
			Meter:             req.Meter,
			CapturingStates:   req.CapturingStates,
			Values:            vals,
			EliminationPasses: res.EliminationPasses,
			Steps:             convertExpectedSteps(steps),
		})

	case "maxflow":
		return marshalJSON(runComposedMaxFlow(ctx, req))
	default:
		return marshalJSON(foldResponse{OK: false, Error: fmt.Sprintf("unknown meter %q", req.Meter)})
	}
}

// runComposedMaxFlow demonstrates algebraic composition: capacitated Max-Flow is not
// a single semiring fold (shared edge caps break distributivity), so we compose our
// Bottleneck (max, min) reducer with a residual-capacity update loop (Widest-Augmenting-Path).
func runComposedMaxFlow(ctx context.Context, req foldRequest) foldResponse {
	if len(req.CapturingStates) < 2 {
		return foldResponse{OK: false, Meter: "maxflow", Error: "need at least 2 boundary doors (source, sink)"}
	}
	src := req.CapturingStates[0]
	sink := req.CapturingStates[1]

	// Build residual capacity map and track all nodes.
	nodeSet := map[int]bool{src: true, sink: true}
	resCap := map[[2]int]float64{}
	for _, e := range req.Edges {
		nodeSet[e.From] = true
		nodeSet[e.To] = true
		if e.From != e.To && e.Weight > 0 {
			resCap[[2]int{e.From, e.To}] += e.Weight
		}
	}
	allNodes := make([]int, 0, len(nodeSet))
	for id := range nodeSet {
		allNodes = append(allNodes, id)
	}
	// Deterministic node order.
	for i := 0; i < len(allNodes); i++ {
		for j := i + 1; j < len(allNodes); j++ {
			if allNodes[j] < allNodes[i] {
				allNodes[i], allNodes[j] = allNodes[j], allNodes[i]
			}
		}
	}

	snapshot := func(pass int, augPath []int) traceStepOut {
		edges := make([]traceEdgeOut, 0)
		for _, u := range allNodes {
			for _, v := range allNodes {
				if c := resCap[[2]int{u, v}]; c > 1e-9 {
					edges = append(edges, traceEdgeOut{
						From:   u,
						To:     v,
						Weight: formatFloat(c),
					})
				}
			}
		}
		return traceStepOut{
			Pass:        pass,
			PivotNodes:  augPath,
			ActiveNodes: allNodes,
			Edges:       edges,
		}
	}

	caps := graph.CapturingStates{graph.NodeID(src), graph.NodeID(sink)}
	steps := []traceStepOut{snapshot(0, nil)}
	totalFlow := 0.0

	for round := 1; round <= 16; round++ {
		// 1. Use the real Bottleneck (max, min) reducer to check widest remaining capacity.
		bEdges := make([]reducer.SemiringEdge[float64], 0, len(resCap))
		for k, c := range resCap {
			if c > 1e-9 {
				bEdges = append(bEdges, reducer.SemiringEdge[float64]{
					SourceNode: graph.NodeID(k[0]),
					TargetNode: graph.NodeID(k[1]),
					Weight:     c,
				})
			}
		}
		res, err := reducer.ReduceSemiringToCapturingStates(
			ctx, semiring.Bottleneck{},
			reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: bEdges},
			reducer.SemiringGuard[float64]{},
		)
		if err != nil {
			return foldResponse{OK: false, Meter: "maxflow", Error: err.Error()}
		}
		widest := res.Values[0][1]
		if widest <= 1e-9 || math.IsInf(widest, 1) || math.IsNaN(widest) {
			break
		}

		// 2. Recover one widest augmenting path achieving `widest` via widest-path search.
		best := map[int]float64{src: math.Inf(1)}
		parent := map[int]int{}
		visited := map[int]bool{}
		for range allNodes {
			u := -1
			bestVal := -1.0
			for _, id := range allNodes {
				if !visited[id] && best[id] > bestVal {
					bestVal = best[id]
					u = id
				}
			}
			if u == -1 || bestVal <= 1e-9 {
				break
			}
			visited[u] = true
			if u == sink {
				break
			}
			for _, v := range allNodes {
				c := resCap[[2]int{u, v}]
				if c > 1e-9 {
					cand := math.Min(best[u], c)
					if cand > best[v] {
						best[v] = cand
						parent[v] = u
					}
				}
			}
		}
		flow := best[sink]
		if flow <= 1e-9 {
			break
		}

		// Reconstruct path src -> ... -> sink and update residual capacities.
		rev := []int{sink}
		for cur := sink; cur != src; {
			prev, ok := parent[cur]
			if !ok {
				break
			}
			rev = append(rev, prev)
			cur = prev
		}
		path := make([]int, len(rev))
		for i := range rev {
			path[i] = rev[len(rev)-1-i]
		}
		for i := 0; i < len(path)-1; i++ {
			u, v := path[i], path[i+1]
			resCap[[2]int{u, v}] -= flow
			resCap[[2]int{v, u}] += flow
		}
		totalFlow += flow
		steps = append(steps, snapshot(round, path))
	}

	return foldResponse{
		OK:              true,
		Meter:           "maxflow",
		CapturingStates: req.CapturingStates,
		Values: [][]string{
			{"0", formatFloat(totalFlow)},
			{"0", "0"},
		},
		EliminationPasses: len(steps) - 1,
		Steps:             steps,
	}
}

func scatterGather(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return marshalJSON(foldResponse{OK: false, Error: "missing JSON request argument"})
	}
	var req foldRequest
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		return marshalJSON(foldResponse{OK: false, Error: fmt.Sprintf("invalid JSON: %v", err)})
	}
	caps := make(graph.CapturingStates, len(req.CapturingStates))
	for i, id := range req.CapturingStates {
		caps[i] = graph.NodeID(id)
	}
	subs := make(map[graph.NodeID]graph.SubdomainID, len(req.Subdomains))
	for k, v := range req.Subdomains {
		var id int
		if _, err := fmt.Sscanf(k, "%d", &id); err == nil {
			subs[graph.NodeID(id)] = graph.SubdomainID(v)
		}
	}
	edges := make([]reducer.SemiringEdge[float64], len(req.Edges))
	for i, e := range req.Edges {
		edges[i] = reducer.SemiringEdge[float64]{
			SourceNode: graph.NodeID(e.From),
			TargetNode: graph.NodeID(e.To),
			Weight:     e.Weight,
		}
	}
	res, err := reducer.ReduceSemiringAcrossSubdomains(
		context.Background(),
		semiring.TropicalMinPlus{},
		reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: edges, Subdomains: subs},
		reducer.TropicalMinPlusGuard(),
	)
	if err != nil {
		return marshalJSON(foldResponse{OK: false, Meter: "fastest", Error: err.Error()})
	}
	return marshalJSON(floatResult(req, res))
}

type agentRequest struct {
	RetryProb float64 `json:"retryProb"`
}

type agentResponse struct {
	OK               bool    `json:"ok"`
	Error            string  `json:"error,omitempty"`
	ResolvedProb     float64 `json:"resolvedProb"`
	EscalatedProb    float64 `json:"escalatedProb"`
	MeanLatencyMS    float64 `json:"meanLatencyMS"`
	StdDevLatencyMS  float64 `json:"stdDevLatencyMS"`
	MeanHops         float64 `json:"meanHops"`
	MeanTokenCost    float64 `json:"meanTokenCost"`
	MeanSurprisal    float64 `json:"meanSurprisal"`
}

func analyzeAgent(_ js.Value, args []js.Value) any {
	var req agentRequest
	if len(args) < 1 || json.Unmarshal([]byte(args[0].String()), &req) != nil {
		return marshalJSON(agentResponse{OK: false, Error: "invalid agent request"})
	}
	passProb := (1.0 - req.RetryProb) * 0.8
	escProb := (1.0 - req.RetryProb) * 0.2
	safeSurprisal := func(p float64) float64 {
		if p <= 0 {
			return 0
		}
		return -math.Log(p)
	}
	wf := agent.Workflow{
		BoundaryStates: graph.CapturingStates{1, 2, 3},
		Transitions: []agent.Transition{
			{From: 1, To: 4, Probability: 1.0, LatencyMS: 0, Hops: 1, TokenCost: 0, Surprisal: 0},
			{From: 4, To: 5, Probability: 1.0, LatencyMS: 100, Hops: 1, TokenCost: 0.02, Surprisal: 0},
			{From: 5, To: 6, Probability: 1.0, LatencyMS: 200, Hops: 1, TokenCost: 0.01, Surprisal: 0},
			{From: 6, To: 2, Probability: passProb, LatencyMS: 60, Hops: 1, TokenCost: 0.01, Surprisal: safeSurprisal(passProb)},
			{From: 6, To: 3, Probability: escProb, LatencyMS: 70, Hops: 1, TokenCost: 0.01, Surprisal: safeSurprisal(escProb)},
			{From: 6, To: 4, Probability: req.RetryProb, LatencyMS: 50, Hops: 1, TokenCost: 0.005, Surprisal: safeSurprisal(req.RetryProb)},
		},
	}
	ctx := context.Background()
	loopRes, err := agent.AnalyzeRetryLoop(ctx, wf)
	if err != nil {
		return marshalJSON(agentResponse{OK: false, Error: err.Error()})
	}
	multiRes, err := agent.AnalyzeMultiMetric(ctx, wf)
	if err != nil {
		return marshalJSON(agentResponse{OK: false, Error: err.Error()})
	}
	resolved, _ := loopRes.At(1, 2)
	escalated, _ := loopRes.At(1, 3)
	multi, _ := multiRes.At(1, 2)
	return marshalJSON(agentResponse{
		OK:              true,
		ResolvedProb:    resolved.Probability,
		EscalatedProb:   escalated.Probability,
		MeanLatencyMS:   resolved.MeanLatencyMS,
		StdDevLatencyMS: resolved.StdDevLatencyMS,
		MeanHops:        multi.MeanHops,
		MeanTokenCost:   multi.MeanTokenCost,
		MeanSurprisal:   multi.MeanSurprisal,
	})
}

type kronRequest struct {
	Y12 float64 `json:"y12"`
	Y13 float64 `json:"y13"`
	Y23 float64 `json:"y23"`
}

type kronResponse struct {
	OK          bool    `json:"ok"`
	Error       string  `json:"error,omitempty"`
	EffectiveY  float64 `json:"effectiveY"`
	Sensitivity float64 `json:"sensitivity"`
}

func kronSensitivity(_ js.Value, args []js.Value) any {
	var req kronRequest
	if len(args) < 1 || json.Unmarshal([]byte(args[0].String()), &req) != nil {
		return marshalJSON(kronResponse{OK: false, Error: "invalid kron request"})
	}
	grid := kron.Grid{
		BoundaryBuses: graph.CapturingStates{1, 2},
		Lines: []kron.Line{
			{From: 1, To: 2, Admittance: req.Y12},
			{From: 1, To: 3, Admittance: req.Y13},
			{From: 2, To: 3, Admittance: req.Y23},
		},
	}
	res, err := kron.ReduceGridWithSensitivity(context.Background(), grid, 1, 3)
	if err != nil {
		return marshalJSON(kronResponse{OK: false, Error: err.Error()})
	}
	eff, _ := res.Circuit.EffectiveAdmittance(1, 2)
	sens, _ := res.EffectiveAdmittanceSensitivity(1, 2)
	return marshalJSON(kronResponse{OK: true, EffectiveY: eff, Sensitivity: sens})
}

func floatResult(req foldRequest, res reducer.SemiringReductionResult[float64]) foldResponse {
	vals := make([][]string, len(res.Values))
	for i, row := range res.Values {
		vals[i] = make([]string, len(row))
		for j, v := range row {
			vals[i][j] = formatFloat(v)
		}
	}
	return foldResponse{
		OK:                true,
		Meter:             req.Meter,
		CapturingStates:   req.CapturingStates,
		Values:            vals,
		EliminationPasses: res.EliminationPasses,
	}
}

func marshalJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

type devopsRequest struct {
	DirectLatency float64 `json:"directLatency"`
	LeakRule      bool    `json:"leakRule"`
}

type devopsResponse struct {
	OK           bool    `json:"ok"`
	Error        string  `json:"error,omitempty"`
	ProdLatency  float64 `json:"prodLatency"`
	ProdHops     float64 `json:"prodHops"`
	LexLatency   float64 `json:"lexLatency"`
	LexHops      float64 `json:"lexHops"`
	FWReachable  bool    `json:"fwReachable"`
	FWPattern    string  `json:"fwPattern"`
}

func devopsAudit(_ js.Value, args []js.Value) any {
	var req devopsRequest
	if len(args) < 1 || json.Unmarshal([]byte(args[0].String()), &req) != nil {
		return marshalJSON(devopsResponse{OK: false, Error: "invalid devops request"})
	}
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}
	meshEdges := []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
		{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: req.DirectLatency, Second: 1}},
		{SourceNode: 1, TargetNode: 5, Weight: semiring.Tuple[float64, float64]{First: 7, Second: 1}},
		{SourceNode: 5, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 8, Second: 1}},
		{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 5, Second: 1}},
		{SourceNode: 3, TargetNode: 4, Weight: semiring.Tuple[float64, float64]{First: 5, Second: 1}},
		{SourceNode: 4, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 5, Second: 1}},
	}
	prodRig := semiring.Product[float64, float64]{
		SemiringA: semiring.TropicalMinPlus{},
		SemiringB: semiring.TropicalMinPlus{},
	}
	lexRig := semiring.Lexicographic[float64, float64]{
		SemiringA: semiring.TropicalMinPlus{},
		SemiringB: semiring.TropicalMinPlus{},
	}
	prodRes, err := reducer.ReduceSemiringToCapturingStates(
		ctx, prodRig,
		reducer.SemiringGraph[semiring.Tuple[float64, float64]]{CapturingStates: caps, Edges: meshEdges},
		reducer.SemiringGuard[semiring.Tuple[float64, float64]]{},
	)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}
	lexRes, err := reducer.ReduceSemiringToCapturingStates(
		ctx, lexRig,
		reducer.SemiringGraph[semiring.Tuple[float64, float64]]{CapturingStates: caps, Edges: meshEdges},
		reducer.SemiringGuard[semiring.Tuple[float64, float64]]{},
	)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}

	// Firewall policy audit: 1=Edge, 2=DB, 3=DMZ, 4=App
	boolEdges := []reducer.SemiringEdge[bool]{
		{SourceNode: 1, TargetNode: 3, Weight: true},
		{SourceNode: 3, TargetNode: 4, Weight: true},
		{SourceNode: 4, TargetNode: 2, Weight: true},
	}
	rxEdges := []reducer.SemiringEdge[string]{
		{SourceNode: 1, TargetNode: 3, Weight: "edge→dmz"},
		{SourceNode: 3, TargetNode: 4, Weight: "→app"},
		{SourceNode: 4, TargetNode: 2, Weight: "→db"},
	}
	if req.LeakRule {
		boolEdges = append(boolEdges, reducer.SemiringEdge[bool]{SourceNode: 3, TargetNode: 2, Weight: true})
		rxEdges = append(rxEdges, reducer.SemiringEdge[string]{SourceNode: 3, TargetNode: 2, Weight: "→[BYPASS]→db"})
	}
	boolRes, err := reducer.ReduceSemiringToCapturingStates(
		ctx, semiring.Boolean{},
		reducer.SemiringGraph[bool]{CapturingStates: caps, Edges: boolEdges},
		reducer.SemiringGuard[bool]{},
	)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}
	rxRes, err := reducer.ReduceSemiringToCapturingStates(
		ctx, semiring.Regexp{},
		reducer.SemiringGraph[string]{CapturingStates: caps, Edges: rxEdges},
		reducer.SemiringGuard[string]{},
	)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}
	return marshalJSON(devopsResponse{
		OK:          true,
		ProdLatency: prodRes.Values[0][1].First,
		ProdHops:    prodRes.Values[0][1].Second,
		LexLatency:  lexRes.Values[0][1].First,
		LexHops:     lexRes.Values[0][1].Second,
		FWReachable: boolRes.Values[0][1],
		FWPattern:   rxRes.Values[0][1],
	})
}

type softwareRequest struct {
	CacheHitRate float64 `json:"cacheHitRate"`
	DBRetryRate  float64 `json:"dbRetryRate"`
}

type softwareResponse struct {
	OK          bool    `json:"ok"`
	Error       string  `json:"error,omitempty"`
	ReachProb   float64 `json:"reachProb"`
	MeanDwellMS float64 `json:"meanDwellMS"`
	Lineage     string  `json:"lineage"`
}

func softwareAudit(_ js.Value, args []js.Value) any {
	var req softwareRequest
	if len(args) < 1 || json.Unmarshal([]byte(args[0].String()), &req) != nil {
		return marshalJSON(softwareResponse{OK: false, Error: "invalid software request"})
	}
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}
	missRate := 1.0 - req.CacheHitRate
	dbExit := 1.0 - req.DBRetryRate

	expEdges := []reducer.SemiringEdge[semiring.ExpectationValue]{
		{SourceNode: 1, TargetNode: 3, Weight: semiring.NewExpectationEdge(1.0, 15)},
		{SourceNode: 3, TargetNode: 4, Weight: semiring.NewExpectationEdge(1.0, 5)},
		{SourceNode: 4, TargetNode: 2, Weight: semiring.NewExpectationEdge(req.CacheHitRate, 2)},
		{SourceNode: 4, TargetNode: 5, Weight: semiring.NewExpectationEdge(missRate, 10)},
		{SourceNode: 5, TargetNode: 5, Weight: semiring.NewExpectationEdge(req.DBRetryRate, 40)},
		{SourceNode: 5, TargetNode: 2, Weight: semiring.NewExpectationEdge(dbExit, 30)},
	}
	expRes, err := reducer.ReduceSemiringToCapturingStates(
		ctx, semiring.Expectation{},
		reducer.SemiringGraph[semiring.ExpectationValue]{CapturingStates: caps, Edges: expEdges},
		reducer.ExpectationGuard(),
	)
	if err != nil {
		return marshalJSON(softwareResponse{OK: false, Error: err.Error()})
	}

	provEdges := []reducer.SemiringEdge[string]{
		{SourceNode: 1, TargetNode: 3, Weight: "auth"},
		{SourceNode: 3, TargetNode: 4, Weight: "cache"},
	}
	if req.CacheHitRate > 0 {
		provEdges = append(provEdges, reducer.SemiringEdge[string]{SourceNode: 4, TargetNode: 2, Weight: "hit"})
	}
	if missRate > 0 {
		provEdges = append(provEdges,
			reducer.SemiringEdge[string]{SourceNode: 4, TargetNode: 5, Weight: "miss"},
			reducer.SemiringEdge[string]{SourceNode: 5, TargetNode: 2, Weight: "db"},
		)
		if req.DBRetryRate > 0 {
			provEdges = append(provEdges, reducer.SemiringEdge[string]{SourceNode: 5, TargetNode: 5, Weight: "db_retry"})
		}
	}
	provRes, err := reducer.ReduceSemiringToCapturingStates(
		ctx, semiring.Provenance{},
		reducer.SemiringGraph[string]{CapturingStates: caps, Edges: provEdges},
		reducer.SemiringGuard[string]{},
	)
	if err != nil {
		return marshalJSON(softwareResponse{OK: false, Error: err.Error()})
	}

	ev := expRes.Values[0][1]
	return marshalJSON(softwareResponse{
		OK:          true,
		ReachProb:   ev.Probability,
		MeanDwellMS: ev.ConditionalMean(),
		Lineage:     provRes.Values[0][1],
	})
}

func main() {
	js.Global().Set("dgsFoldBox", js.FuncOf(traceFold))
	js.Global().Set("dgsTraceFold", js.FuncOf(traceFold))
	js.Global().Set("dgsScatterGather", js.FuncOf(scatterGather))
	js.Global().Set("dgsAnalyzeAgent", js.FuncOf(analyzeAgent))
	js.Global().Set("dgsKronSensitivity", js.FuncOf(kronSensitivity))
	js.Global().Set("dgsDevOpsAudit", js.FuncOf(devopsAudit))
	js.Global().Set("dgsSoftwareAudit", js.FuncOf(softwareAudit))
	select {}
}

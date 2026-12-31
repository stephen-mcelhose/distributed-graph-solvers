//go:build js && wasm

// Package main compiles the real distributed-graph-solvers Go engine into a
// browser-callable WebAssembly module for the interactive learning companion.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"syscall/js"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/agent"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/kron"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/netkat"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/pipeline"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stephen-mcelhose/distributed-graph-solvers/learn/internal/maxflow"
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
		return marshalJSON(runComposedMaxFlow(ctx, req, false))
	case "maxflow_dijkstra":
		return marshalJSON(runComposedMaxFlow(ctx, req, true))
	default:
		return marshalJSON(foldResponse{OK: false, Error: fmt.Sprintf("unknown meter %q", req.Meter)})
	}
}

// runComposedMaxFlow runs either the 2-pass pure-semiring solver (Bottleneck + ShortLex)
// or the classical O(V^2) widest-path Dijkstra baseline for side-by-side comparison.
func runComposedMaxFlow(ctx context.Context, req foldRequest, useDijkstra bool) foldResponse {
	meter := "maxflow"
	if useDijkstra {
		meter = "maxflow_dijkstra"
	}
	if len(req.CapturingStates) < 2 {
		return foldResponse{OK: false, Meter: meter, Error: "need at least 2 boundary doors (source, sink)"}
	}
	src := graph.NodeID(req.CapturingStates[0])
	sink := graph.NodeID(req.CapturingStates[1])
	links := make([]routing.Link, len(req.Edges))
	for i, e := range req.Edges {
		links[i] = routing.Link{
			Source: graph.NodeID(e.From),
			Target: graph.NodeID(e.To),
			Weight: e.Weight,
		}
	}
	topo := routing.Topology{
		BoundaryRouters: graph.CapturingStates{src, sink},
		Links:           links,
	}
	var (
		res maxflow.Result
		err error
	)
	if useDijkstra {
		res, err = maxflow.ComputeMaxFlowDijkstra(ctx, topo, src, sink)
	} else {
		res, err = maxflow.ComputeMaxFlowSemiring(ctx, topo, src, sink)
	}
	if err != nil {
		return foldResponse{OK: false, Meter: meter, Error: err.Error()}
	}

	toTraceEdges := func(ls []routing.Link) []traceEdgeOut {
		out := make([]traceEdgeOut, len(ls))
		for i, l := range ls {
			out[i] = traceEdgeOut{From: int(l.Source), To: int(l.Target), Weight: formatFloat(l.Weight)}
		}
		return out
	}
	active := toIntSlice(res.ActiveNodeList)
	steps := make([]traceStepOut, 0, len(res.Rounds)+1)
	steps = append(steps, traceStepOut{
		Pass:        0,
		ActiveNodes: active,
		Edges:       toTraceEdges(res.InitialLinks),
	})
	for _, rnd := range res.Rounds {
		steps = append(steps, traceStepOut{
			Pass:        rnd.Round,
			PivotNodes:  toIntSlice(rnd.Path),
			ActiveNodes: active,
			Edges:       toTraceEdges(rnd.ResidualLinks),
		})
	}
	return foldResponse{
		OK:              true,
		Meter:           meter,
		CapturingStates: req.CapturingStates,
		Values: [][]string{
			{"0", formatFloat(res.TotalFlow)},
			{"0", "0"},
		},
		EliminationPasses: len(res.Rounds),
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
	links := make([]routing.Link, len(req.Edges))
	for i, e := range req.Edges {
		links[i] = routing.Link{
			Source: graph.NodeID(e.From),
			Target: graph.NodeID(e.To),
			Weight: e.Weight,
		}
	}
	table, err := routing.ReduceShortestPaths(
		context.Background(),
		routing.Topology{BoundaryRouters: caps, Links: links, Zones: subs},
	)
	if err != nil {
		return marshalJSON(foldResponse{OK: false, Meter: "fastest", Error: err.Error()})
	}
	vals := make([][]string, len(table.Values))
	for i, row := range table.Values {
		vals[i] = make([]string, len(row))
		for j, v := range row {
			vals[i][j] = formatFloat(v)
		}
	}
	return marshalJSON(foldResponse{
		OK:                true,
		Meter:             "fastest",
		CapturingStates:   req.CapturingStates,
		Values:            vals,
		EliminationPasses: table.EliminationPasses,
	})
}

type agentRequest struct {
	RetryProb float64 `json:"retryProb"`
}

type agentResponse struct {
	OK              bool    `json:"ok"`
	Error           string  `json:"error,omitempty"`
	ResolvedProb    float64 `json:"resolvedProb"`
	EscalatedProb   float64 `json:"escalatedProb"`
	MeanLatencyMS   float64 `json:"meanLatencyMS"`
	StdDevLatencyMS float64 `json:"stdDevLatencyMS"`
	MeanHops        float64 `json:"meanHops"`
	MeanTokenCost   float64 `json:"meanTokenCost"`
	MeanSurprisal   float64 `json:"meanSurprisal"`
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
	OK          bool    `json:"ok"`
	Error       string  `json:"error,omitempty"`
	ProdLatency float64 `json:"prodLatency"`
	ProdHops    float64 `json:"prodHops"`
	LexLatency  float64 `json:"lexLatency"`
	LexHops     float64 `json:"lexHops"`
	FWReachable bool    `json:"fwReachable"`
	FWPattern   string  `json:"fwPattern"`
}

func devopsAudit(_ js.Value, args []js.Value) any {
	var req devopsRequest
	if len(args) < 1 || json.Unmarshal([]byte(args[0].String()), &req) != nil {
		return marshalJSON(devopsResponse{OK: false, Error: "invalid devops request"})
	}
	ctx := context.Background()
	caps := graph.CapturingStates{1, 2}

	// Coupled tie-breaker via real routing.ReduceLowestCostFewestHops domain wrapper:
	meshTopo := routing.Topology{
		BoundaryRouters: caps,
		Links: []routing.Link{
			{Source: 1, Target: 2, Weight: req.DirectLatency},
			{Source: 1, Target: 5, Weight: 7},
			{Source: 5, Target: 2, Weight: 8},
			{Source: 1, Target: 3, Weight: 5},
			{Source: 3, Target: 4, Weight: 5},
			{Source: 4, Target: 2, Weight: 5},
		},
	}
	lexTable, err := routing.ReduceLowestCostFewestHops(ctx, meshTopo)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}
	lexMetric, _ := lexTable.At(1, 2)

	// Side-by-side anti-pattern comparison: independent Product channels (not recommended for tie-breaking).
	prodEdges := make([]reducer.SemiringEdge[semiring.Tuple[float64, float64]], len(meshTopo.Links))
	for i, l := range meshTopo.Links {
		prodEdges[i] = reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
			SourceNode: l.Source,
			TargetNode: l.Target,
			Weight:     semiring.Tuple[float64, float64]{First: l.Weight, Second: 1},
		}
	}
	prodRig := semiring.Product[float64, float64]{
		SemiringA: semiring.TropicalMinPlus{},
		SemiringB: semiring.TropicalMinPlus{},
	}
	prodRes, err := reducer.ReduceSemiringToCapturingStates(
		ctx, prodRig,
		reducer.SemiringGraph[semiring.Tuple[float64, float64]]{CapturingStates: caps, Edges: prodEdges},
		reducer.SemiringGuard[semiring.Tuple[float64, float64]]{},
	)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}

	// Firewall policy audit via real netkat.VerifyReachability & netkat.SynthesizePathExpressions:
	rules := []netkat.Rule{
		{Source: 1, Target: 3, Label: "edge→dmz"},
		{Source: 3, Target: 4, Label: "→app"},
		{Source: 4, Target: 2, Label: "→db"},
	}
	if req.LeakRule {
		rules = append(rules, netkat.Rule{Source: 3, Target: 2, Label: "→[BYPASS]→db"})
	}
	policy := netkat.PolicyGraph{BoundaryPorts: caps, Rules: rules}
	reachTable, err := netkat.VerifyReachability(ctx, policy)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}
	pathTable, err := netkat.SynthesizePathExpressions(ctx, policy)
	if err != nil {
		return marshalJSON(devopsResponse{OK: false, Error: err.Error()})
	}
	reachable, _ := reachTable.CanReach(1, 2)
	pattern, _ := pathTable.PathExpression(1, 2)
	return marshalJSON(devopsResponse{
		OK:          true,
		ProdLatency: prodRes.Values[0][1].First,
		ProdHops:    prodRes.Values[0][1].Second,
		LexLatency:  lexMetric.Cost,
		LexHops:     lexMetric.Hops,
		FWReachable: reachable,
		FWPattern:   pattern,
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
	pipe := pipeline.Pipeline{
		BoundaryStates: graph.CapturingStates{1, 2},
		Steps: []pipeline.ServiceStep{
			{From: 1, To: 3, Probability: 1.0, LatencyMS: 15, LineageTag: "auth"},
			{From: 3, To: 4, Probability: 1.0, LatencyMS: 5, LineageTag: "cache"},
			{From: 4, To: 2, Probability: req.CacheHitRate, LatencyMS: 2, LineageTag: "hit"},
			{From: 4, To: 5, Probability: 1.0 - req.CacheHitRate, LatencyMS: 10, LineageTag: "miss"},
			{From: 5, To: 5, Probability: req.DBRetryRate, LatencyMS: 40, LineageTag: "db_retry"},
			{From: 5, To: 2, Probability: 1.0 - req.DBRetryRate, LatencyMS: 30, LineageTag: "db"},
		},
	}
	dwellRes, err := pipeline.AnalyzeSLADwellTime(ctx, pipe)
	if err != nil {
		return marshalJSON(softwareResponse{OK: false, Error: err.Error()})
	}
	linRes, err := pipeline.TraceDependencyLineage(ctx, pipe)
	if err != nil {
		return marshalJSON(softwareResponse{OK: false, Error: err.Error()})
	}
	dwell, _ := dwellRes.At(1, 2)
	lineage, _ := linRes.Lineage(1, 2)
	return marshalJSON(softwareResponse{
		OK:          true,
		ReachProb:   dwell.CompletionProbability,
		MeanDwellMS: dwell.MeanDwellMS,
		Lineage:     lineage,
	})
}

type goalRequest struct {
	SelfGrade     float64 `json:"selfGrade"`
	WithSelfGrade bool    `json:"withSelfGrade"`
}

type goalResponse struct {
	OK             bool    `json:"ok"`
	Error          string  `json:"error,omitempty"`
	RewardHacking  bool    `json:"rewardHacking"`
	BestGoalGain   float64 `json:"bestGoalGain"`
	LatencyMS      float64 `json:"latencyMS"`
	FastestLatency float64 `json:"fastestLatency"`
}

// goalPlanSteps is the research-agent plan shown in the Goal Fitness tab:
// 1=Task, 2=Goal met, 3=Search, 4=Quick draft, 5=Thorough research, 6=Verify, 7=Cached answer.
func goalPlanSteps(req goalRequest) []agent.PlanStep {
	steps := []agent.PlanStep{
		{From: 1, To: 3, GoalGain: 1, LatencyMS: 50},
		{From: 3, To: 4, GoalGain: 3, LatencyMS: 100},
		{From: 3, To: 5, GoalGain: 6, LatencyMS: 400},
		{From: 3, To: 7, GoalGain: 6, LatencyMS: 150},
		{From: 4, To: 6, GoalGain: 1, LatencyMS: 60},
		{From: 5, To: 6, GoalGain: 1, LatencyMS: 60},
		{From: 7, To: 6, GoalGain: 1, LatencyMS: 60},
		{From: 6, To: 2, GoalGain: 2, LatencyMS: 20},
	}
	if req.WithSelfGrade {
		steps = append(steps, agent.PlanStep{From: 4, To: 4, GoalGain: req.SelfGrade, LatencyMS: 10})
	}
	return steps
}

func goalFitness(_ js.Value, args []js.Value) any {
	var req goalRequest
	if len(args) < 1 || json.Unmarshal([]byte(args[0].String()), &req) != nil {
		return marshalJSON(goalResponse{OK: false, Error: "invalid goal request"})
	}
	ctx := context.Background()
	steps := goalPlanSteps(req)
	res, err := agent.AnalyzeGoalFitness(ctx, agent.Plan{
		BoundaryStates: graph.CapturingStates{1, 2},
		Steps:          steps,
	})
	if err != nil {
		var hazard *reducer.CycleHazardError
		return marshalJSON(goalResponse{OK: false, Error: err.Error(), RewardHacking: errors.As(err, &hazard)})
	}
	fit, _ := res.At(1, 2)

	// Contrast: the plain fastest route ignores goal quality entirely.
	links := make([]routing.Link, len(steps))
	for i, s := range steps {
		links[i] = routing.Link{Source: s.From, Target: s.To, Weight: s.LatencyMS}
	}
	fastest, err := routing.ReduceShortestPaths(ctx, routing.Topology{
		BoundaryRouters: graph.CapturingStates{1, 2},
		Links:           links,
	})
	if err != nil {
		return marshalJSON(goalResponse{OK: false, Error: err.Error()})
	}
	fastestMS, _ := fastest.At(1, 2)
	return marshalJSON(goalResponse{
		OK:             true,
		BestGoalGain:   fit.BestGoalGain,
		LatencyMS:      fit.LatencyMS,
		FastestLatency: fastestMS,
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
	js.Global().Set("dgsGoalFitness", js.FuncOf(goalFitness))
	select {}
}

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
	default:
		return marshalJSON(foldResponse{OK: false, Error: fmt.Sprintf("unknown meter %q", req.Meter)})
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

func main() {
	js.Global().Set("dgsFoldBox", js.FuncOf(traceFold))
	js.Global().Set("dgsTraceFold", js.FuncOf(traceFold))
	js.Global().Set("dgsScatterGather", js.FuncOf(scatterGather))
	js.Global().Set("dgsAnalyzeAgent", js.FuncOf(analyzeAgent))
	js.Global().Set("dgsKronSensitivity", js.FuncOf(kronSensitivity))
	select {}
}

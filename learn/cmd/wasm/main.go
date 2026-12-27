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

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

type foldEdgeInput struct {
	From   int     `json:"from"`
	To     int     `json:"to"`
	Weight float64 `json:"weight"`
	Active bool    `json:"active"`
}

type foldRequest struct {
	Meter           string          `json:"meter"` // "fastest", "widest", "reachable", "probability"
	CapturingStates []int           `json:"capturingStates"`
	Edges           []foldEdgeInput `json:"edges"`
}

type foldResponse struct {
	OK                bool       `json:"ok"`
	Error             string     `json:"error,omitempty"`
	Meter             string     `json:"meter"`
	CapturingStates   []int      `json:"capturingStates"`
	Values            [][]string `json:"values,omitempty"`
	EliminationPasses int        `json:"eliminationPasses"`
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

func foldBox(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return marshalResp(foldResponse{OK: false, Error: "missing JSON request argument"})
	}
	var req foldRequest
	if err := json.Unmarshal([]byte(args[0].String()), &req); err != nil {
		return marshalResp(foldResponse{OK: false, Error: fmt.Sprintf("invalid JSON: %v", err)})
	}

	caps := make(graph.CapturingStates, len(req.CapturingStates))
	for i, id := range req.CapturingStates {
		caps[i] = graph.NodeID(id)
	}
	ctx := context.Background()

	switch req.Meter {
	case "fastest":
		edges := make([]reducer.SemiringEdge[float64], 0, len(req.Edges))
		for _, e := range req.Edges {
			edges = append(edges, reducer.SemiringEdge[float64]{
				SourceNode: graph.NodeID(e.From),
				TargetNode: graph.NodeID(e.To),
				Weight:     e.Weight,
			})
		}
		res, err := reducer.ReduceSemiringToCapturingStates(
			ctx, semiring.TropicalMinPlus{},
			reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: edges},
			reducer.TropicalMinPlusGuard(),
		)
		if err != nil {
			return marshalResp(foldResponse{OK: false, Meter: req.Meter, Error: err.Error()})
		}
		return marshalResp(floatResult(req, res))

	case "widest":
		edges := make([]reducer.SemiringEdge[float64], 0, len(req.Edges))
		for _, e := range req.Edges {
			edges = append(edges, reducer.SemiringEdge[float64]{
				SourceNode: graph.NodeID(e.From),
				TargetNode: graph.NodeID(e.To),
				Weight:     e.Weight,
			})
		}
		res, err := reducer.ReduceSemiringToCapturingStates(
			ctx, semiring.Bottleneck{},
			reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: edges},
			reducer.SemiringGuard[float64]{},
		)
		if err != nil {
			return marshalResp(foldResponse{OK: false, Meter: req.Meter, Error: err.Error()})
		}
		return marshalResp(floatResult(req, res))

	case "probability":
		edges := make([]reducer.SemiringEdge[float64], 0, len(req.Edges))
		for _, e := range req.Edges {
			edges = append(edges, reducer.SemiringEdge[float64]{
				SourceNode: graph.NodeID(e.From),
				TargetNode: graph.NodeID(e.To),
				Weight:     e.Weight,
			})
		}
		res, err := reducer.ReduceSemiringToCapturingStates(
			ctx, semiring.SumProduct{},
			reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: edges},
			reducer.SumProductGuard(),
		)
		if err != nil {
			return marshalResp(foldResponse{OK: false, Meter: req.Meter, Error: err.Error()})
		}
		return marshalResp(floatResult(req, res))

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
		res, err := reducer.ReduceSemiringToCapturingStates(
			ctx, semiring.Boolean{},
			reducer.SemiringGraph[bool]{CapturingStates: caps, Edges: edges},
			reducer.SemiringGuard[bool]{},
		)
		if err != nil {
			return marshalResp(foldResponse{OK: false, Meter: req.Meter, Error: err.Error()})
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
		return marshalResp(foldResponse{
			OK:                true,
			Meter:             req.Meter,
			CapturingStates:   req.CapturingStates,
			Values:            vals,
			EliminationPasses: res.EliminationPasses,
		})

	default:
		return marshalResp(foldResponse{OK: false, Error: fmt.Sprintf("unknown meter %q", req.Meter)})
	}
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

func marshalResp(resp foldResponse) string {
	b, _ := json.Marshal(resp)
	return string(b)
}

func main() {
	js.Global().Set("dgsFoldBox", js.FuncOf(foldBox))
	select {} // keep WASM runtime alive
}

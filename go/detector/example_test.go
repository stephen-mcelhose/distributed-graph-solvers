package detector_test

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter/otel"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/detector"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

// Example_otlpLangGraphPathShift demonstrates the complete Phase 7
// Telemetry-to-Detector loop using canonical OpenTelemetry OTLP Trace JSON
// (open-telemetry/opentelemetry-proto/examples/trace.json) annotated with
// LangGraph/GenAI attributes (LANGSMITH_OTEL_ENABLED=true, langgraph_node,
// gen_ai.usage.*).
//
// A 4-node agent graph (router -> retriever -> responder, with an overlapping
// parallel tool_lookup child) is reduced onto CapturingStates {router, responder}.
// When retriever latency degrades by +50 ms in window 2, PathShiftDetector
// emits a boundary-attributed CalibrationProposal targeting route:router->responder.
func Example_otlpLangGraphPathShift() {
	const (
		routerNode    graph.NodeID = 1
		retrieverNode graph.NodeID = 2
		toolNode      graph.NodeID = 3
		responderNode graph.NodeID = 4
	)

	registry, err := adapter.NewNodeRegistry(map[string]graph.NodeID{
		"router":      routerNode,
		"retriever":   retrieverNode,
		"tool_lookup": toolNode,
		"responder":   responderNode,
	})
	if err != nil {
		panic(err)
	}
	otelAdapter, err := otel.NewOTelSpanAdapter(registry, adapter.ObjectiveDurationMS)
	if err != nil {
		panic(err)
	}

	pathDetector, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
		DetectorID:          "langgraph_latency_guard",
		Aggregation:         measurement.AggregateMean,
		IncludeSojourn:      false,
		RegressionThreshold: 20.0,
		Hygiene:             detector.HygienePolicy{RequireCleanWindow: false},
	})
	if err != nil {
		panic(err)
	}

	// Window 1 (baseline): router -> retriever (15 ms) -> responder (10 ms) = 25 ms.
	baselineTrace := []byte(`{
		"resourceSpans": [{
			"resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "support-agent"}}]},
			"scopeSpans": [{"spans": [
				{"spanId": "s_router", "name": "route", "startTimeUnixNano": "1000000000", "endTimeUnixNano": "1040000000",
					"attributes": [{"key": "langgraph_node", "value": {"stringValue": "router"}}]},
				{"spanId": "s_ret", "parentSpanId": "s_router", "name": "retrieve", "startTimeUnixNano": "1005000000", "endTimeUnixNano": "1020000000",
					"attributes": [{"key": "langgraph_node", "value": {"stringValue": "retriever"}}]},
				{"spanId": "s_tool", "parentSpanId": "s_router", "name": "lookup", "startTimeUnixNano": "1008000000", "endTimeUnixNano": "1028000000",
					"attributes": [{"key": "langgraph_node", "value": {"stringValue": "tool_lookup"}}]},
				{"spanId": "s_resp", "parentSpanId": "s_ret", "name": "respond", "startTimeUnixNano": "1020000000", "endTimeUnixNano": "1030000000",
					"attributes": [
						{"key": "langgraph_node", "value": {"stringValue": "responder"}},
						{"key": "gen_ai.usage.input_tokens", "value": {"intValue": "420"}},
						{"key": "gen_ai.usage.output_tokens", "value": {"intValue": "85"}}
					]}
			]}]
		}]
	}`)

	// Window 2 (regressed): retriever degrades from 15 ms to 65 ms (+50 ms).
	regressedTrace := []byte(`{
		"resourceSpans": [{
			"resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "support-agent"}}]},
			"scopeSpans": [{"spans": [
				{"spanId": "s_router", "name": "route", "startTimeUnixNano": "2000000000", "endTimeUnixNano": "2090000000",
					"attributes": [{"key": "langgraph_node", "value": {"stringValue": "router"}}]},
				{"spanId": "s_ret", "parentSpanId": "s_router", "name": "retrieve", "startTimeUnixNano": "2005000000", "endTimeUnixNano": "2070000000",
					"attributes": [{"key": "langgraph_node", "value": {"stringValue": "retriever"}}]},
				{"spanId": "s_tool", "parentSpanId": "s_router", "name": "lookup", "startTimeUnixNano": "2008000000", "endTimeUnixNano": "2028000000",
					"attributes": [{"key": "langgraph_node", "value": {"stringValue": "tool_lookup"}}]},
				{"spanId": "s_resp", "parentSpanId": "s_ret", "name": "respond", "startTimeUnixNano": "2070000000", "endTimeUnixNano": "2080000000",
					"attributes": [{"key": "langgraph_node", "value": {"stringValue": "responder"}}]}
			]}]
		}]
	}`)

	ctx := context.Background()
	w1, err := otelAdapter.Normalize(baselineTrace, measurement.WindowSpec{
		WindowID: "run_001", StreamID: "support-agent",
		CapturingStates: graph.CapturingStates{routerNode, responderNode},
	})
	if err != nil {
		panic(err)
	}
	w2, err := otelAdapter.Normalize(regressedTrace, measurement.WindowSpec{
		WindowID: "run_002", StreamID: "support-agent",
		CapturingStates: graph.CapturingStates{routerNode, responderNode},
	})
	if err != nil {
		panic(err)
	}

	if _, err := pathDetector.Evaluate(ctx, w1); err != nil {
		panic(err)
	}
	proposals, err := pathDetector.Evaluate(ctx, w2)
	if err != nil {
		panic(err)
	}

	for _, p := range proposals {
		fmt.Printf("detector=%s knob=%s delta=+%.0fms\n", p.DetectorID, p.TargetKnob, p.SuggestedDelta)
	}
	// Output:
	// detector=langgraph_latency_guard knob=route:router->responder delta=+50ms
}

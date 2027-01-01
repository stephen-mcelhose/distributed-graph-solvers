package otel_test

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter/otel"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func TestOTelSpanAdapter_Properties(t *testing.T) {
	t.Run("MUST reject unsupported objectives in NewOTelSpanAdapter", func(t *testing.T) {
		if _, err := otel.NewOTelSpanAdapter(nil, adapter.Objective("bogus")); err == nil {
			t.Fatal("expected error for unsupported objective")
		}
	})

	t.Run("MUST reject empty raw payload or invalid WindowSpec in Normalize", func(t *testing.T) {
		a, err := otel.NewOTelSpanAdapter(nil, adapter.ObjectiveDurationMS)
		if err != nil {
			t.Fatal(err)
		}
		validWindow := measurement.WindowSpec{
			WindowID:        "w1",
			StreamID:        "s1",
			CapturingStates: graph.CapturingStates{1},
		}
		if _, err := a.Normalize(nil, validWindow); err == nil {
			t.Fatal("expected error for empty raw payload")
		}
		if _, err := a.Normalize([]byte(`{"resourceSpans":[]}`), measurement.WindowSpec{CapturingStates: graph.CapturingStates{1}}); err == nil {
			t.Fatal("expected error for empty WindowID")
		}
		if _, err := a.Normalize([]byte(`{"resourceSpans":[]}`), measurement.WindowSpec{WindowID: "w1"}); err == nil {
			t.Fatal("expected error for empty CapturingStates")
		}
	})

	t.Run("MUST reject malformed JSON and spans with endTimeUnixNano before startTimeUnixNano", func(t *testing.T) {
		a, _ := otel.NewOTelSpanAdapter(nil, adapter.ObjectiveDurationMS)
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1}}

		if _, err := a.Normalize([]byte(`{invalid`), win); err == nil {
			t.Fatal("expected error for malformed JSON")
		}

		inverted := []byte(`{
			"resourceSpans": [{
				"resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "gateway"}}]},
				"scopeSpans": [{"spans": [{
					"spanId": "s1",
					"name": "GET /",
					"startTimeUnixNano": "2000000000",
					"endTimeUnixNano": "1000000000"
				}]}]
			}]
		}`)
		if _, err := a.Normalize(inverted, win); err == nil {
			t.Fatal("expected error for inverted timestamps")
		}

		// Duplicate spanId in same trace, self-parenting, and negative/NaN token strings MUST be rejected.
		for name, payload := range map[string]string{
			"self_parent": `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"s"}}]},"scopeSpans":[{"spans":[{"spanId":"x","parentSpanId":"x","name":"a","startTimeUnixNano":"1000","endTimeUnixNano":"2000"}]}]}]}`,
			"dup_span_id": `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"s"}}]},"scopeSpans":[{"spans":[{"spanId":"x","name":"a","startTimeUnixNano":"1000","endTimeUnixNano":"2000"},{"spanId":"x","name":"b","startTimeUnixNano":"2000","endTimeUnixNano":"3000"}]}]}]}`,
			"nan_tokens":  `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"s"}}]},"scopeSpans":[{"spans":[{"spanId":"x","name":"a","startTimeUnixNano":"1000","endTimeUnixNano":"2000","attributes":[{"key":"gen_ai.usage.input_tokens","value":{"intValue":"NaN"}}]}]}]}]}`,
			"neg_tokens":  `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"s"}}]},"scopeSpans":[{"spans":[{"spanId":"x","name":"a","startTimeUnixNano":"1000","endTimeUnixNano":"2000","attributes":[{"key":"gen_ai.usage.output_tokens","value":{"intValue":"-5"}}]}]}]}]}`,
		} {
			if _, err := a.Normalize([]byte(payload), win); err == nil {
				t.Fatalf("expected error for %s payload", name)
			}
		}

		// Duplicate CapturingStates MUST be rejected.
		dupWin := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 1}}
		if _, err := a.Normalize([]byte(`{"resourceSpans":[]}`), dupWin); err == nil {
			t.Fatal("expected error for duplicate CapturingStates")
		}
	})

	t.Run("MUST omit transition edges for root and orphan spans while preserving node metrics", func(t *testing.T) {
		a, _ := otel.NewOTelSpanAdapter(nil, adapter.ObjectiveCount)
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1}}
		raw := []byte(`{
			"resourceSpans": [{
				"resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "api"}}]},
				"scopeSpans": [{"spans": [
					{"spanId": "root", "name": "req", "startTimeUnixNano": "1000000000", "endTimeUnixNano": "1010000000"},
					{"spanId": "orphan", "parentSpanId": "missing_parent", "name": "cb", "startTimeUnixNano": "1020000000", "endTimeUnixNano": "1025000000"}
				]}]
			}]
		}`)

		batch, err := a.Normalize(raw, win)
		if err != nil {
			t.Fatalf("Normalize: %v", err)
		}
		if len(batch.Transitions) != 0 {
			t.Fatalf("got %d transitions for root+orphan spans, want 0", len(batch.Transitions))
		}
		if len(batch.NodeMetrics) != 4 { // 2 spans * (self_time_ms + duration_ms)
			t.Fatalf("got %d node metrics, want 4", len(batch.NodeMetrics))
		}
	})

	t.Run("MUST compute non-negative interval-union self_time_ms when parallel child spans overlap", func(t *testing.T) {
		reg, _ := adapter.NewNodeRegistry(map[string]graph.NodeID{
			"planner": 1,
			"tool_a":  2,
			"tool_b":  3,
		})
		a, _ := otel.NewOTelSpanAdapter(reg, adapter.ObjectiveDurationMS)
		win := measurement.WindowSpec{WindowID: "w_parallel", StreamID: "agent_run", CapturingStates: graph.CapturingStates{1}}

		// Parent [0, 100ms]; tool_a [10, 80ms] (70ms); tool_b [20, 90ms] (70ms).
		// Naive sum would be 100 - 140 = -40ms.
		// Clamped union is [10, 90ms] = 80ms -> self_time_ms = 20ms.
		raw := []byte(`{
			"resourceSpans": [{
				"resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "langgraph-app"}}]},
				"scopeSpans": [{"spans": [
					{
						"spanId": "p",
						"name": "plan",
						"startTimeUnixNano": "1000000000",
						"endTimeUnixNano":   "1100000000",
						"attributes": [{"key": "langgraph_node", "value": {"stringValue": "planner"}}]
					},
					{
						"spanId": "c1",
						"parentSpanId": "p",
						"name": "search",
						"startTimeUnixNano": "1010000000",
						"endTimeUnixNano":   "1080000000",
						"attributes": [
							{"key": "langgraph_node", "value": {"stringValue": "tool_a"}},
							{"key": "gen_ai.usage.input_tokens", "value": {"intValue": "120"}},
							{"key": "gen_ai.usage.output_tokens", "value": {"intValue": "30"}}
						]
					},
					{
						"spanId": "c2",
						"parentSpanId": "p",
						"name": "db_lookup",
						"startTimeUnixNano": "1020000000",
						"endTimeUnixNano":   "1090000000",
						"attributes": [{"key": "langgraph_node", "value": {"stringValue": "tool_b"}}]
					}
				]}]
			}]
		}`)

		batch, err := a.Normalize(raw, win)
		if err != nil {
			t.Fatalf("Normalize: %v", err)
		}

		var plannerSojourn float64
		var foundSojourn, foundInTok, foundOutTok bool
		for _, m := range batch.NodeMetrics {
			if m.Node == 1 && m.MetricName == otel.MetricSelfTimeMS {
				plannerSojourn = m.Value
				foundSojourn = true
			}
			if m.Node == 2 && m.MetricName == otel.MetricInputTokens && m.Value == 120 {
				foundInTok = true
			}
			if m.Node == 2 && m.MetricName == otel.MetricOutputTokens && m.Value == 30 {
				foundOutTok = true
			}
		}
		if !foundSojourn || math.Abs(plannerSojourn-20.0) > 1e-9 {
			t.Fatalf("planner self_time_ms = %v (found=%v), want 20.0", plannerSojourn, foundSojourn)
		}
		if !foundInTok || !foundOutTok {
			t.Fatalf("expected gen_ai token metrics, got in=%v out=%v", foundInTok, foundOutTok)
		}
		if len(batch.Transitions) != 2 {
			t.Fatalf("got %d transitions, want 2", len(batch.Transitions))
		}
	})

	t.Run("MUST extract edge weights matching each supported Objective", func(t *testing.T) {
		raw := []byte(`{
			"resourceSpans": [{
				"resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "agent"}}]},
				"scopeSpans": [{"spans": [
					{
						"spanId": "p",
						"name": "root",
						"startTimeUnixNano": "1000000000",
						"endTimeUnixNano":   "1050000000",
						"attributes": [{"key": "langgraph_node", "value": {"stringValue": "router"}}]
					},
					{
						"spanId": "c",
						"parentSpanId": "p",
						"name": "llm",
						"startTimeUnixNano": "1010000000",
						"endTimeUnixNano":   "1035000000",
						"status": {"code": 2},
						"attributes": [
							{"key": "langgraph_node", "value": {"stringValue": "coder"}},
							{"key": "gen_ai.usage.input_tokens", "value": {"intValue": "200"}},
							{"key": "gen_ai.usage.output_tokens", "value": {"intValue": "50"}}
						]
					}
				]}]
			}]
		}`)
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1}}

		cases := []struct {
			obj  adapter.Objective
			want float64
		}{
			{adapter.ObjectiveCount, 1.0},
			{adapter.ObjectiveDurationMS, 25.0},
			{adapter.ObjectiveTokenCost, 250.0},
			{adapter.ObjectiveErrorRate, 1.0},
		}
		for _, tc := range cases {
			a, err := otel.NewOTelSpanAdapter(nil, tc.obj)
			if err != nil {
				t.Fatalf("NewOTelSpanAdapter(%q): %v", tc.obj, err)
			}
			batch, err := a.Normalize(raw, win)
			if err != nil {
				t.Fatalf("Normalize(%q): %v", tc.obj, err)
			}
			if len(batch.Transitions) != 1 || math.Abs(batch.Transitions[0].Weight-tc.want) > 1e-9 {
				t.Fatalf("objective %q: got %+v, want weight=%v", tc.obj, batch.Transitions, tc.want)
			}
		}
	})
}

func TestOTelSpanAdapter_Invariants(t *testing.T) {
	t.Run("MUST always produce self_time_ms in [0, duration_ms] for arbitrary overlapping child intervals", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			parentStart := int64(1_000_000_000)
			parentDurMS := rapid.Int64Range(1, 500).Draw(t, "parentDurMS")
			parentEnd := parentStart + parentDurMS*1_000_000

			childCount := rapid.IntRange(0, 8).Draw(t, "childCount")
			spans := []map[string]any{
				{
					"spanId":            "parent",
					"name":              "parent",
					"startTimeUnixNano": fmt.Sprintf("%d", parentStart),
					"endTimeUnixNano":   fmt.Sprintf("%d", parentEnd),
				},
			}
			for i := range childCount {
				// Allow children to start/end slightly outside parent bounds too (clock skew).
				cStart := parentStart + rapid.Int64Range(-50, parentDurMS+50).Draw(t, fmt.Sprintf("cStart_%d", i))*1_000_000
				cDur := rapid.Int64Range(0, 200).Draw(t, fmt.Sprintf("cDur_%d", i)) * 1_000_000
				spans = append(spans, map[string]any{
					"spanId":            fmt.Sprintf("child_%d", i),
					"parentSpanId":      "parent",
					"name":              fmt.Sprintf("child_%d", i),
					"startTimeUnixNano": fmt.Sprintf("%d", cStart),
					"endTimeUnixNano":   fmt.Sprintf("%d", cStart+cDur),
				})
			}

			raw, err := json.Marshal(map[string]any{
				"resourceSpans": []map[string]any{{
					"resource":   map[string]any{"attributes": []map[string]any{{"key": "service.name", "value": map[string]any{"stringValue": "svc"}}}},
					"scopeSpans": []map[string]any{{"spans": spans}},
				}},
			})
			if err != nil {
				t.Fatal(err)
			}

			a, _ := otel.NewOTelSpanAdapter(nil, adapter.ObjectiveDurationMS)
			batch, err := a.Normalize(raw, measurement.WindowSpec{
				WindowID:        "w_prop",
				StreamID:        "s_prop",
				CapturingStates: graph.CapturingStates{1},
			})
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}

			// Every span emits MetricSelfTimeMS immediately followed by its own MetricDurationMS.
			for i := 0; i < len(batch.NodeMetrics); i++ {
				if batch.NodeMetrics[i].MetricName != otel.MetricSelfTimeMS {
					continue
				}
				if i+1 >= len(batch.NodeMetrics) || batch.NodeMetrics[i+1].MetricName != otel.MetricDurationMS {
					t.Fatalf("expected MetricDurationMS immediately after MetricSelfTimeMS at index %d", i)
				}
				sojourn := batch.NodeMetrics[i].Value
				dur := batch.NodeMetrics[i+1].Value
				if !(0.0 <= sojourn && sojourn <= dur+1e-9) {
					t.Fatalf("self_time_ms=%v outside [0, duration_ms=%v]", sojourn, dur)
				}
			}
		})
	})
}

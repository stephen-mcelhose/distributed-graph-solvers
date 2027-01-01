# `go/adapter` & `go/adapter/otel` — Telemetry Ingestion & Normalization *(Experimental / Prototype)*

> **Status:** Early prototype. APIs, metric names, and attribute resolution rules are evolving based on real-trace feedback.

Normalizes microservice and LangChain/LangGraph OpenTelemetry (OTLP JSON) trace payloads into `measurement.TransitionEvent` and `measurement.NodeMetricEvent` batches, preserving span timestamps (`ObservedAt`) and non-negative per-node self time (`self_time_ms`).

## Quick Walkthrough

```go
registry, _ := adapter.NewNodeRegistry(map[string]graph.NodeID{
    "router": 1, "retriever": 2, "tool_lookup": 3, "responder": 4,
})
otelAdapter, _ := otel.NewOTelSpanAdapter(registry, adapter.ObjectiveDurationMS)

batch, err := otelAdapter.Normalize(otlpJSON, windowSpec)
// batch.Transitions -> directed parent->child edges weighted by Objective
// batch.NodeMetrics -> non-negative self_time_ms, duration_ms, input_tokens, output_tokens
```

Run the complete end-to-end trace-to-proposal example:
```bash
cd go && go test -v -run Example_otlpLangGraphPathShift ./detector
```

## Prototype Limits
- Accepts OTLP Trace **JSON** only (no gRPC/protobuf receiver yet).
- Span node resolution follows fixed precedence (`langgraph_node` > `langsmith.span.kind:name` > `service.name` > `span.name`).
- Parallel child spans are clamped to `[parentStart, parentEnd]` and merged via interval union so `self_time_ms` stays in `[0, duration_ms]`.

## Domain Prose Read-Aloud (Contributor Reference)

- **Deterministic Registry ([`NewNodeRegistry`](types.go#L77) / [`Resolve`](types.go#L101)):** Pre-registers known boundary names to exact `graph.NodeID`s, and maps dynamically observed service or `langgraph_node` names via a positive FNV-1a hash with collision probing so out-of-order span arrivals always resolve to identical `NodeID`s.
- **OTLP JSON Normalization ([`OTelSpanAdapter.Normalize`](otel/adapter.go#L74)):** Validates the raw payload and `WindowSpec`, parses `resourceSpans[].scopeSpans[].spans[]` with stdlib `encoding/json`, resolves each span's node name (`langgraph_node` > `langsmith.span.kind:name` > `service.name` > `span.name`), computes non-negative `self_time_ms` via clamped child interval unions, emits `NodeMetricEvent`s (`self_time_ms`, `duration_ms`, `input_tokens`, `output_tokens`), and pairs `(traceId, parentSpanId) → (traceId, spanId)` into directed `TransitionEvent`s weighted by `Objective`.

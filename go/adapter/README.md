# `go/adapter` & `go/adapter/otel` — Telemetry Ingestion & Normalization

Normalizes raw microservice and LangChain/LangGraph OpenTelemetry (OTLP JSON) trace payloads into strongly typed `measurement.TransitionEvent` and `measurement.NodeMetricEvent` batches while preserving exact span timestamps (`ObservedAt`) and non-negative per-node sojourn times (`self_time_ms`).

## Domain Prose Read-Aloud

- **Deterministic Registry ([`NewNodeRegistry`](types.go#L77) / [`Resolve`](types.go#L101)):** Pre-registers known boundary names to exact `graph.NodeID`s, and maps dynamically observed service or `langgraph_node` names via a positive FNV-1a hash with collision probing so out-of-order span arrivals always resolve to identical `NodeID`s.
- **OTLP JSON Normalization ([`OTelSpanAdapter.Normalize`](otel/adapter.go#L74)):** Validates the raw payload and `WindowSpec`, parses `resourceSpans[].scopeSpans[].spans[]` with stdlib `encoding/json`, resolves each span's node name (`langgraph_node` > `langsmith.span.kind:name` > `service.name` > `span.name`), computes non-negative `self_time_ms` via clamped child interval unions, emits `NodeMetricEvent`s (`self_time_ms`, `duration_ms`, `input_tokens`, `output_tokens`), and pairs `(traceId, parentSpanId) → (traceId, spanId)` into directed `TransitionEvent`s weighted by `Objective`.

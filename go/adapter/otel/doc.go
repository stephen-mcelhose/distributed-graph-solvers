// Package otel normalizes OpenTelemetry OTLP JSON trace payloads (from both
// distributed microservices and LangChain/LangGraph agents with
// LANGSMITH_OTEL_ENABLED=true) into canonical [adapter.NormalizedBatch] records.
//
// It uses only the Go standard library (encoding/json), preserves exact span
// end timestamps (ObservedAt), computes non-negative per-node sojourn times
// (self_time_ms) via clamped child interval unions, and pairs parentSpanId to
// spanId (scoped by traceId) into directed [measurement.TransitionEvent] records.
package otel

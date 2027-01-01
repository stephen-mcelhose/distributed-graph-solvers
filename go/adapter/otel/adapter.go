package otel

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

// Metric channel names emitted by OTelSpanAdapter into measurement.NodeMetricEvent.
const (
	MetricSelfTimeMS   = "self_time_ms"
	MetricDurationMS   = "duration_ms"
	MetricInputTokens  = "input_tokens"
	MetricOutputTokens = "output_tokens"
)

// OTelSpanAdapter parses canonical OTLP JSON trace payloads into strongly typed
// TransitionEvent and NodeMetricEvent batches.
type OTelSpanAdapter struct {
	registry  *adapter.NodeRegistry
	objective adapter.Objective
}

// NewOTelSpanAdapter constructs a validated OTelSpanAdapter. If registry is nil,
// a fresh empty NodeRegistry is allocated.
func NewOTelSpanAdapter(
	registry *adapter.NodeRegistry,
	objective adapter.Objective,
) (*OTelSpanAdapter, error) {
	if !objective.IsValid() {
		return nil, fmt.Errorf("unsupported telemetry objective %q", objective)
	}
	if registry == nil {
		var err error
		registry, err = adapter.NewNodeRegistry(nil)
		if err != nil {
			return nil, err
		}
	}
	return &OTelSpanAdapter{
		registry:  registry,
		objective: objective,
	}, nil
}

// Name returns the stable identifier for this telemetry adapter.
func (a *OTelSpanAdapter) Name() string {
	return "otel_json"
}

// Normalize parses an OTLP JSON trace payload (resourceSpans[].scopeSpans[].spans[])
// and returns a NormalizedBatch pinned to window.
//
// Every span emits a non-negative "self_time_ms" (clamped child interval-union
// self time) and "duration_ms" NodeMetricEvent, plus "input_tokens" and
// "output_tokens" when gen_ai.usage.* attributes are present. Every span whose
// (traceId, parentSpanId) resolves within the batch emits a directed
// parent->child TransitionEvent weighted by the adapter's Objective. Root spans
// and orphan spans emit NodeMetricEvents without fabricating invalid edges.
//
// Returns an error if raw is empty or malformed JSON, window has an empty
// WindowID or empty/duplicate CapturingStates, or any span has missing/invalid
// timestamps, negative/non-finite token counts, duplicate (traceId, spanId), or
// self-parenting (parentSpanId == spanId).
//
// References (Trick T-11):
//   - https://github.com/open-telemetry/opentelemetry-proto/blob/main/examples/trace.json
//   - https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/connector/spanmetricsconnector/README.md
func (a *OTelSpanAdapter) Normalize(
	raw []byte,
	window measurement.WindowSpec,
) (adapter.NormalizedBatch, error) {
	if err := validateNormalizeInputs(raw, window); err != nil {
		return adapter.NormalizedBatch{}, err
	}

	var payload otlpTracePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return adapter.NormalizedBatch{}, fmt.Errorf("parse OTLP trace JSON: %w", err)
	}

	spans, err := extractSpans(payload)
	if err != nil {
		return adapter.NormalizedBatch{}, err
	}

	byID, childrenByParent, err := indexSpansAndResolveNodes(spans, a.registry)
	if err != nil {
		return adapter.NormalizedBatch{}, err
	}

	nodeMetrics := emitSpanNodeMetrics(spans, childrenByParent, window.StreamID)
	transitions := emitSpanTransitions(spans, byID, window.StreamID, a.objective)

	return adapter.NormalizedBatch{
		Window: measurement.WindowSpec{
			WindowID:        window.WindowID,
			StreamID:        window.StreamID,
			CapturingStates: slices.Clone(window.CapturingStates),
			Subdomains:      maps.Clone(window.Subdomains),
		},
		Transitions: transitions,
		NodeMetrics: nodeMetrics,
		Registry:    a.registry.Clone(),
	}, nil
}

func validateNormalizeInputs(raw []byte, window measurement.WindowSpec) error {
	if len(raw) == 0 {
		return errors.New("raw OTLP payload cannot be empty")
	}
	if window.WindowID == "" {
		return errors.New("window ID cannot be empty")
	}
	if len(window.CapturingStates) == 0 {
		return errors.New("capturing states cannot be empty")
	}
	seen := make(map[int64]struct{}, len(window.CapturingStates))
	for _, id := range window.CapturingStates {
		if _, dup := seen[int64(id)]; dup {
			return fmt.Errorf("duplicate capturing state %d", id)
		}
		seen[int64(id)] = struct{}{}
	}
	return nil
}

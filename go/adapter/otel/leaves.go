package otel

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

type otlpTracePayload struct {
	ResourceSpans []otlpResourceSpan `json:"resourceSpans"`
}

type otlpResourceSpan struct {
	Resource   otlpResource    `json:"resource"`
	ScopeSpans []otlpScopeSpan `json:"scopeSpans"`
}

type otlpResource struct {
	Attributes []otlpKeyValue `json:"attributes"`
}

type otlpScopeSpan struct {
	Spans []otlpSpan `json:"spans"`
}

type otlpSpan struct {
	TraceID           string         `json:"traceId"`
	SpanID            string         `json:"spanId"`
	ParentSpanID      string         `json:"parentSpanId"`
	Name              string         `json:"name"`
	StartTimeUnixNano string         `json:"startTimeUnixNano"`
	EndTimeUnixNano   string         `json:"endTimeUnixNano"`
	Attributes        []otlpKeyValue `json:"attributes"`
	Status            otlpStatus     `json:"status"`
}

type otlpStatus struct {
	Code int `json:"code"` // OTLP StatusCode: 0=UNSET, 1=OK, 2=ERROR
}

type otlpKeyValue struct {
	Key   string       `json:"key"`
	Value otlpAnyValue `json:"value"`
}

type otlpAnyValue struct {
	StringValue *string  `json:"stringValue"`
	IntValue    *string  `json:"intValue"`
	DoubleValue *float64 `json:"doubleValue"`
}

type spanKey struct {
	traceID string
	spanID  string
}

type parsedSpan struct {
	key             spanKey
	parentKey       spanKey
	hasParent       bool
	nodeName        string
	nodeID          graph.NodeID
	startNano       int64
	endNano         int64
	durationMS      float64
	inputTokens     float64
	hasInputTokens  bool
	outputTokens    float64
	hasOutputTokens bool
	isError         bool
}

type timeInterval struct {
	start int64
	end   int64
}

func extractSpans(payload otlpTracePayload) ([]parsedSpan, error) {
	var out []parsedSpan
	for _, rs := range payload.ResourceSpans {
		serviceName := findStringAttr(rs.Resource.Attributes, "service.name")
		for _, ss := range rs.ScopeSpans {
			for _, raw := range ss.Spans {
				ps, err := parseSingleSpan(raw, serviceName)
				if err != nil {
					return nil, err
				}
				out = append(out, ps)
			}
		}
	}
	return out, nil
}

func parseSingleSpan(raw otlpSpan, serviceName string) (parsedSpan, error) {
	if raw.SpanID == "" {
		return parsedSpan{}, fmt.Errorf("span %q has empty spanId", raw.Name)
	}
	if raw.ParentSpanID != "" && raw.ParentSpanID == raw.SpanID {
		return parsedSpan{}, fmt.Errorf("span %q cannot be its own parent", raw.SpanID)
	}
	startNano, endNano, err := parseSpanTimestamps(raw)
	if err != nil {
		return parsedSpan{}, err
	}

	nodeName := resolveSpanNodeName(raw, serviceName)
	if nodeName == "" {
		return parsedSpan{}, fmt.Errorf("span %q has no langgraph_node, service.name, or span name", raw.SpanID)
	}

	inTok, hasIn, err := findNonNegativeAttr(raw.Attributes, "gen_ai.usage.input_tokens", raw.SpanID)
	if err != nil {
		return parsedSpan{}, err
	}
	outTok, hasOut, err := findNonNegativeAttr(raw.Attributes, "gen_ai.usage.output_tokens", raw.SpanID)
	if err != nil {
		return parsedSpan{}, err
	}
	if !(inTok+outTok < math.Inf(1)) {
		return parsedSpan{}, fmt.Errorf("span %q token total overflows float64", raw.SpanID)
	}

	return parsedSpan{
		key:             spanKey{traceID: raw.TraceID, spanID: raw.SpanID},
		parentKey:       spanKey{traceID: raw.TraceID, spanID: raw.ParentSpanID},
		hasParent:       raw.ParentSpanID != "",
		nodeName:        nodeName,
		startNano:       startNano,
		endNano:         endNano,
		durationMS:      float64(endNano-startNano) / 1e6,
		inputTokens:     inTok,
		hasInputTokens:  hasIn,
		outputTokens:    outTok,
		hasOutputTokens: hasOut,
		isError:         raw.Status.Code == 2,
	}, nil
}

func parseSpanTimestamps(raw otlpSpan) (int64, int64, error) {
	startNano, err := parseUnixNano(raw.StartTimeUnixNano, "startTimeUnixNano", raw.SpanID)
	if err != nil {
		return 0, 0, err
	}
	endNano, err := parseUnixNano(raw.EndTimeUnixNano, "endTimeUnixNano", raw.SpanID)
	if err != nil {
		return 0, 0, err
	}
	if startNano < 0 || endNano < startNano {
		return 0, 0, fmt.Errorf("span %q has invalid timestamps [%d, %d]", raw.SpanID, startNano, endNano)
	}
	return startNano, endNano, nil
}

// resolveSpanNodeName prioritizes LangGraph/agent node labels over service.name
// and span name so multi-agent graphs do not collapse into a single service.
func resolveSpanNodeName(raw otlpSpan, serviceName string) string {
	if node := findStringAttr(raw.Attributes, "langgraph_node"); node != "" {
		return node
	}
	if kind := findStringAttr(raw.Attributes, "langsmith.span.kind"); kind != "" && raw.Name != "" {
		return kind + ":" + raw.Name
	}
	if serviceName != "" {
		return serviceName
	}
	return raw.Name
}

func indexSpansAndResolveNodes(
	spans []parsedSpan,
	registry *adapter.NodeRegistry,
) (map[spanKey]parsedSpan, map[spanKey][]timeInterval, error) {
	// Validate duplicate (traceId, spanId) before mutating registry so failed
	// payloads never leak ghost node names into registry.
	seenKeys := make(map[spanKey]struct{}, len(spans))
	for i := range spans {
		if _, dup := seenKeys[spans[i].key]; dup {
			return nil, nil, fmt.Errorf("duplicate spanId %q in trace %q", spans[i].key.spanID, spans[i].key.traceID)
		}
		seenKeys[spans[i].key] = struct{}{}
	}

	// Resolve unique node names in sorted order for strict arrival-order invariance.
	uniqueNames := collectSortedUniqueNodeNames(spans)
	nameToID := make(map[string]graph.NodeID, len(uniqueNames))
	for _, name := range uniqueNames {
		id, err := registry.Resolve(name)
		if err != nil {
			return nil, nil, err
		}
		nameToID[name] = id
	}

	byID := make(map[spanKey]parsedSpan, len(spans))
	childrenByParent := make(map[spanKey][]timeInterval, len(spans))
	for i := range spans {
		spans[i].nodeID = nameToID[spans[i].nodeName]
		byID[spans[i].key] = spans[i]
		if spans[i].hasParent {
			childrenByParent[spans[i].parentKey] = append(
				childrenByParent[spans[i].parentKey],
				timeInterval{start: spans[i].startNano, end: spans[i].endNano},
			)
		}
	}
	return byID, childrenByParent, nil
}

func collectSortedUniqueNodeNames(spans []parsedSpan) []string {
	seen := make(map[string]struct{}, len(spans))
	names := make([]string, 0, len(spans))
	for _, sp := range spans {
		if _, ok := seen[sp.nodeName]; !ok {
			seen[sp.nodeName] = struct{}{}
			names = append(names, sp.nodeName)
		}
	}
	slices.Sort(names)
	return names
}

func emitSpanNodeMetrics(
	spans []parsedSpan,
	childrenByParent map[spanKey][]timeInterval,
	streamID string,
) []measurement.NodeMetricEvent {
	metrics := make([]measurement.NodeMetricEvent, 0, len(spans)*2)
	for _, sp := range spans {
		observedAt := time.Unix(0, sp.endNano).UTC()
		sojournMS := computeClampedSelfTimeMS(sp.startNano, sp.endNano, childrenByParent[sp.key])

		metrics = append(metrics,
			measurement.NodeMetricEvent{
				StreamID:   streamID,
				ObservedAt: observedAt,
				Node:       sp.nodeID,
				MetricName: MetricSelfTimeMS,
				Value:      sojournMS,
			},
			measurement.NodeMetricEvent{
				StreamID:   streamID,
				ObservedAt: observedAt,
				Node:       sp.nodeID,
				MetricName: MetricDurationMS,
				Value:      sp.durationMS,
			},
		)
		if sp.hasInputTokens {
			metrics = append(metrics, measurement.NodeMetricEvent{
				StreamID:   streamID,
				ObservedAt: observedAt,
				Node:       sp.nodeID,
				MetricName: MetricInputTokens,
				Value:      sp.inputTokens,
			})
		}
		if sp.hasOutputTokens {
			metrics = append(metrics, measurement.NodeMetricEvent{
				StreamID:   streamID,
				ObservedAt: observedAt,
				Node:       sp.nodeID,
				MetricName: MetricOutputTokens,
				Value:      sp.outputTokens,
			})
		}
	}
	return metrics
}

// computeClampedSelfTimeMS computes parent duration minus the interval union of
// child [start, end] intervals clamped to [parentStart, parentEnd], preventing
// negative self times when parallel child spans overlap (Trick T-11; matches
// OpenTelemetry Collector spanmetricsconnector histogram.self_time semantics:
// https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/connector/spanmetricsconnector/README.md).
func computeClampedSelfTimeMS(
	parentStart, parentEnd int64,
	children []timeInterval,
) float64 {
	total := parentEnd - parentStart
	if total <= 0 || len(children) == 0 {
		return float64(max(total, 0)) / 1e6
	}

	clamped := make([]timeInterval, 0, len(children))
	for _, ch := range children {
		s := max(ch.start, parentStart)
		e := min(ch.end, parentEnd)
		if e > s {
			clamped = append(clamped, timeInterval{start: s, end: e})
		}
	}
	if len(clamped) == 0 {
		return float64(total) / 1e6
	}

	slices.SortFunc(clamped, func(a, b timeInterval) int {
		if d := cmp.Compare(a.start, b.start); d != 0 {
			return d
		}
		return cmp.Compare(a.end, b.end)
	})

	covered := int64(0)
	curStart, curEnd := clamped[0].start, clamped[0].end
	for _, iv := range clamped[1:] {
		if iv.start <= curEnd {
			curEnd = max(curEnd, iv.end)
		} else {
			covered += curEnd - curStart
			curStart, curEnd = iv.start, iv.end
		}
	}
	covered += curEnd - curStart

	selfNano := max(total-covered, 0)
	return float64(selfNano) / 1e6
}

func emitSpanTransitions(
	spans []parsedSpan,
	byID map[spanKey]parsedSpan,
	streamID string,
	objective adapter.Objective,
) []measurement.TransitionEvent {
	transitions := make([]measurement.TransitionEvent, 0, len(spans))
	for _, sp := range spans {
		if !sp.hasParent {
			continue
		}
		parent, ok := byID[sp.parentKey]
		if !ok {
			continue
		}
		transitions = append(transitions, measurement.TransitionEvent{
			StreamID:   streamID,
			ObservedAt: time.Unix(0, sp.endNano).UTC(),
			SourceNode: parent.nodeID,
			TargetNode: sp.nodeID,
			Weight:     edgeWeightForObjective(sp, objective),
		})
	}
	return transitions
}

func edgeWeightForObjective(sp parsedSpan, objective adapter.Objective) float64 {
	switch objective {
	case adapter.ObjectiveDurationMS:
		return sp.durationMS
	case adapter.ObjectiveTokenCost:
		return sp.inputTokens + sp.outputTokens
	case adapter.ObjectiveErrorRate:
		if sp.isError {
			return 1.0
		}
		return 0.0
	default:
		return 1.0
	}
}

func parseUnixNano(raw, field, spanID string) (int64, error) {
	if raw == "" {
		return 0, fmt.Errorf("span %q missing %s", spanID, field)
	}
	val, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("span %q invalid %s %q: %w", spanID, field, raw, err)
	}
	return val, nil
}

func findStringAttr(attrs []otlpKeyValue, key string) string {
	for _, kv := range attrs {
		if kv.Key == key && kv.Value.StringValue != nil {
			return *kv.Value.StringValue
		}
	}
	return ""
}

func findNonNegativeAttr(attrs []otlpKeyValue, key, spanID string) (float64, bool, error) {
	for _, kv := range attrs {
		if kv.Key != key {
			continue
		}
		if kv.Value.DoubleValue != nil {
			v := *kv.Value.DoubleValue
			if !(0.0 <= v && v < math.Inf(1)) {
				return 0, false, fmt.Errorf("span %q attribute %q must be finite and non-negative, got %v", spanID, key, v)
			}
			return v, true, nil
		}
		if kv.Value.IntValue != nil {
			iv, err := strconv.ParseInt(*kv.Value.IntValue, 10, 64)
			if err != nil || iv < 0 {
				return 0, false, fmt.Errorf("span %q attribute %q must be a non-negative integer, got %q", spanID, key, *kv.Value.IntValue)
			}
			return float64(iv), true, nil
		}
	}
	return 0, false, nil
}

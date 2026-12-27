package adapter

import (
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"sync"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

// Objective selects which scalar edge weight an adapter extracts into
// [measurement.TransitionEvent.Weight].
type Objective string

const (
	// ObjectiveCount emits weight 1.0 per observed parent-to-child transition.
	ObjectiveCount Objective = "count"

	// ObjectiveDurationMS emits the child span's elapsed duration in milliseconds.
	ObjectiveDurationMS Objective = "duration_ms"

	// ObjectiveTokenCost emits total LLM tokens (input + output) consumed by the child span.
	ObjectiveTokenCost Objective = "token_cost"

	// ObjectiveErrorRate emits 1.0 for errored child spans and 0.0 for successful spans.
	ObjectiveErrorRate Objective = "error_rate"
)

// IsValid reports whether o is a supported telemetry edge objective.
func (o Objective) IsValid() bool {
	switch o {
	case ObjectiveCount, ObjectiveDurationMS, ObjectiveTokenCost, ObjectiveErrorRate:
		return true
	default:
		return false
	}
}

// NormalizedBatch holds canonical measurement events produced from a single
// telemetry payload, pinned to a caller-supplied WindowSpec and accompanied by
// the deterministic NodeRegistry used to resolve node names.
type NormalizedBatch struct {
	Window      measurement.WindowSpec
	Transitions []measurement.TransitionEvent
	NodeMetrics []measurement.NodeMetricEvent
	Registry    *NodeRegistry
}

// TelemetryAdapter normalizes a raw telemetry payload into a strongly typed
// NormalizedBatch for a given WindowSpec.
type TelemetryAdapter interface {
	// Name returns the stable identifier for this adapter implementation.
	Name() string
	// Normalize parses raw telemetry bytes and maps them into canonical events pinned to window.
	Normalize(raw []byte, window measurement.WindowSpec) (NormalizedBatch, error)
}

// NodeRegistry maintains a thread-safe, deterministic, bidirectional mapping
// between string telemetry node names (e.g., OTel service.name or
// langgraph_node) and integer [graph.NodeID] values.
//
// Pre-registered names retain their exact assigned NodeIDs. Dynamically seen
// names are assigned a deterministic positive FNV-1a derived NodeID with
// collision probing so out-of-order span arrivals resolve consistently.
type NodeRegistry struct {
	mu       sync.RWMutex
	nameToID map[string]graph.NodeID
	idToName map[graph.NodeID]string
}

// NewNodeRegistry constructs a NodeRegistry seeded with optional preRegistered
// name-to-NodeID bindings. It rejects empty names, non-positive NodeIDs, and
// duplicate NodeID bindings.
func NewNodeRegistry(preRegistered map[string]graph.NodeID) (*NodeRegistry, error) {
	reg := &NodeRegistry{
		nameToID: make(map[string]graph.NodeID, len(preRegistered)),
		idToName: make(map[graph.NodeID]string, len(preRegistered)),
	}
	for name, id := range preRegistered {
		if name == "" {
			return nil, errors.New("node name cannot be empty")
		}
		if id <= 0 {
			return nil, fmt.Errorf("node ID for %q must be positive, got %d", name, id)
		}
		if prev, exists := reg.idToName[id]; exists && prev != name {
			return nil, fmt.Errorf("duplicate node ID %d assigned to %q and %q", id, prev, name)
		}
		reg.nameToID[name] = id
		reg.idToName[id] = name
	}
	return reg, nil
}

// Resolve returns the deterministic NodeID for name, registering it on first
// observation using a positive FNV-1a hash (with collision probing if needed).
// Returns an error if r is nil or name is empty.
func (r *NodeRegistry) Resolve(name string) (graph.NodeID, error) {
	if r == nil {
		return 0, errors.New("node registry cannot be nil")
	}
	if name == "" {
		return 0, errors.New("node name cannot be empty")
	}

	r.mu.RLock()
	if id, ok := r.nameToID[name]; ok {
		r.mu.RUnlock()
		return id, nil
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.nameToID[name]; ok {
		return id, nil
	}

	candidate := hashNameToNodeID(name)
	for {
		if existing, taken := r.idToName[candidate]; !taken || existing == name {
			r.nameToID[name] = candidate
			r.idToName[candidate] = name
			return candidate, nil
		}
		candidate = nextPositiveNodeID(candidate)
	}
}

// Name looks up the canonical string node name for id.
func (r *NodeRegistry) Name(id graph.NodeID) (string, bool) {
	if r == nil {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	name, ok := r.idToName[id]
	return name, ok
}

// Clone returns an independent deep copy of the registry.
func (r *NodeRegistry) Clone() *NodeRegistry {
	if r == nil {
		return &NodeRegistry{
			nameToID: make(map[string]graph.NodeID),
			idToName: make(map[graph.NodeID]string),
		}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return &NodeRegistry{
		nameToID: maps.Clone(r.nameToID),
		idToName: maps.Clone(r.idToName),
	}
}

func hashNameToNodeID(name string) graph.NodeID {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name))
	raw := int64(h.Sum64() & 0x7fffffffffffffff)
	if raw == 0 {
		raw = 1
	}
	return graph.NodeID(raw)
}

func nextPositiveNodeID(id graph.NodeID) graph.NodeID {
	if id == graph.NodeID(0x7fffffffffffffff) {
		return 1
	}
	return id + 1
}

// Package adapter defines the strongly typed telemetry ingestion contract
// shared across microservice and agentic trace adapters.
//
// Every adapter normalizes raw telemetry payloads into a [NormalizedBatch]
// containing canonical [measurement.TransitionEvent] and
// [measurement.NodeMetricEvent] records alongside a deterministic bidirectional
// [NodeRegistry] mapping string service/agent names to [graph.NodeID] values.
package adapter

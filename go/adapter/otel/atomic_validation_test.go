package otel_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter/otel"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func TestOTelSpanAdapter_AtomicDuplicateValidation(t *testing.T) {
	t.Run("MUST NOT leak node names into registry when duplicate spanId validation fails", func(t *testing.T) {
		reg, err := adapter.NewNodeRegistry(nil)
		require.NoError(t, err)

		adp, err := otel.NewOTelSpanAdapter(reg, adapter.ObjectiveCount)
		require.NoError(t, err)

		payload := []byte(`{
			"resourceSpans": [{
				"resource": {
					"attributes": [{"key": "service.name", "value": {"stringValue": "ghost_svc"}}]
				},
				"scopeSpans": [{
					"spans": [
						{"traceId": "t1", "spanId": "dup", "name": "op", "startTimeUnixNano": "1000000", "endTimeUnixNano": "2000000"},
						{"traceId": "t1", "spanId": "dup", "name": "op", "startTimeUnixNano": "2000000", "endTimeUnixNano": "3000000"}
					]
				}]
			}]
		}`)

		window := measurement.WindowSpec{
			WindowID:        "w_dup",
			StreamID:        "s_atomic",
			CapturingStates: graph.CapturingStates{1},
		}

		_, err = adp.Normalize(payload, window)
		require.Error(t, err)
		_, exists := reg.Name(1)
		require.False(t, exists, "failed Normalize must not mutate NodeRegistry")
	})
}

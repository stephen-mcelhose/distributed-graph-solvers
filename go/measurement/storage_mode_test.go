package measurement_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func TestStorageMode_Properties(t *testing.T) {
	t.Run("MUST accept sparse and dense StorageMode and reject unknown or empty values", func(t *testing.T) {
		require.True(t, measurement.StorageModeSparse.IsValid())
		require.True(t, measurement.StorageModeDense.IsValid())
		require.False(t, measurement.StorageMode("").IsValid())
		require.False(t, measurement.StorageMode("csr").IsValid())
	})
}

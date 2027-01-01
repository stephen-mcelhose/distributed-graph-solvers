package graph

import (
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestOperatorFamily_Properties(t *testing.T) {
	t.Run("MUST accept every declared OperatorFamily and reject unknown or empty values", func(t *testing.T) {
		for _, valid := range []OperatorFamily{
			OperatorFamilyEquilibrium,
			OperatorFamilyMarkovTransition,
			OperatorFamilyAcyclicPath,
			OperatorFamilyTropicalMinPlus,
			OperatorFamilyTropicalMaxPlus,
			OperatorFamilyBottleneck,
			OperatorFamilySumProduct,
			OperatorFamilyMaxProduct,
			OperatorFamilyBoolean,
		} {
			require.True(t, valid.IsValid(), "expected %q to be valid", valid)
		}
		for _, invalid := range []OperatorFamily{"", "tropical", "unknown"} {
			require.False(t, invalid.IsValid(), "expected %q to be invalid", invalid)
		}
	})
}

func TestStorageMode_Properties(t *testing.T) {
	t.Run("MUST accept sparse and dense StorageMode and reject unknown or empty values", func(t *testing.T) {
		require.True(t, StorageModeSparse.IsValid())
		require.True(t, StorageModeDense.IsValid())
		require.False(t, StorageMode("").IsValid())
		require.False(t, StorageMode("csr").IsValid())
	})
}

func TestBoundaryOperator_Properties(t *testing.T) {
	t.Run("MUST return the exact matrix entry for any CapturingStates pair and (0, false) for unknown nodes", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(1, 6).Draw(rt, "m")
			caps := make(CapturingStates, m)
			for i := range m {
				caps[i] = NodeID(500 - i*13) // arbitrary unsorted IDs
			}
			vals := make([][]float64, m)
			for r := range m {
				vals[r] = make([]float64, m)
				for c := range m {
					vals[r][c] = rapid.Float64Range(-100.0, 100.0).Draw(rt, "v")
				}
			}
			op := BoundaryOperator{CapturingStates: caps, Values: vals}

			for r := range m {
				for c := range m {
					got, ok := op.At(caps[r], caps[c])
					require.True(rt, ok)
					require.Equal(rt, vals[r][c], got)
				}
			}

			got, ok := op.At(99999, caps[0])
			require.False(rt, ok)
			require.Equal(rt, 0.0, got)

			got, ok = op.At(caps[0], 99999)
			require.False(rt, ok)
			require.Equal(rt, 0.0, got)
		})
	})

	t.Run("MUST return (0, false) on truncated or jagged Values slices", func(t *testing.T) {
		op := BoundaryOperator{
			CapturingStates: CapturingStates{1, 2},
			Values:          [][]float64{{1.0}}, // row 0 short, row 1 missing
		}
		_, ok := op.At(1, 2)
		require.False(t, ok)
		_, ok = op.At(2, 1)
		require.False(t, ok)
	})
}

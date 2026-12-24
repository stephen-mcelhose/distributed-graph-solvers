package reducer

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stretchr/testify/require"
)

func TestPivotGuards_rejectHazards(t *testing.T) {
	t.Run("tropicalMinPlusNegativeSelfLoop", func(t *testing.T) {
		var negErr *NegativeCycleError
		err := checkTropicalMinPlusPivotPair(10, 11, -1.0, 2.0, 2.0, 0.0)
		require.ErrorAs(t, err, &negErr)
		require.Equal(t, []graph.NodeID{10}, negErr.PivotNodes)

		err = checkTropicalMinPlusScalarPivot(12, -0.5)
		require.ErrorAs(t, err, &negErr)
		require.Equal(t, []graph.NodeID{12}, negErr.PivotNodes)
	})

	t.Run("tropicalMinPlusNegativeTwoCycle", func(t *testing.T) {
		var negErr *NegativeCycleError
		err := checkTropicalMinPlusPivotPair(10, 11, 0.0, -3.0, 2.0, 0.0)
		require.ErrorAs(t, err, &negErr)
		require.Equal(t, []graph.NodeID{10, 11}, negErr.PivotNodes)
		require.InDelta(t, -1.0, negErr.CycleWeight, 1e-12)
	})

	t.Run("tropicalMaxPlusPositiveCycles", func(t *testing.T) {
		var hazErr *CycleHazardError
		err := checkTropicalMaxPlusPivotPair(20, 21, 0.0, 4.0, -1.0, 0.0)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, "tropical_max_plus", hazErr.Domain)
		require.Equal(t, []graph.NodeID{20, 21}, hazErr.PivotNodes)

		err = checkTropicalMaxPlusScalarPivot(22, 1.5)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, []graph.NodeID{22}, hazErr.PivotNodes)

		require.NoError(t, checkTropicalMaxPlusPivotPair(20, 21, -2.0, 1.0, -1.0, 0.0))
	})

	t.Run("maxProductAmplificationHazards", func(t *testing.T) {
		var hazErr *CycleHazardError
		err := checkMaxProductPivotPair(30, 31, 1.2, 0.5, 0.5, 0.8)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, "max_product", hazErr.Domain)
		require.Equal(t, []graph.NodeID{30}, hazErr.PivotNodes)

		err = checkMaxProductPivotPair(30, 31, 0.5, 2.0, 0.6, 0.5)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, []graph.NodeID{30, 31}, hazErr.PivotNodes)

		err = checkMaxProductScalarPivot(32, 1.01)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, []graph.NodeID{32}, hazErr.PivotNodes)

		require.NoError(t, checkMaxProductPivotPair(30, 31, 0.9, 1.0, 1.0, 0.8))
	})
}

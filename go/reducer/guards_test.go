package reducer

import (
	"math"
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

	t.Run("logPositiveOffDiagonalHazards", func(t *testing.T) {
		var hazErr *CycleHazardError
		// p01 + p10 = 5.0 + (-10.0) = -5.0 < 0, but p01 = +5.0 is invalid in Log domain (<= 0).
		err := checkLogPivotPair(40, 41, -1.0, 5.0, -10.0, -1.0)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, "log", hazErr.Domain)
		require.Equal(t, []graph.NodeID{40, 41}, hazErr.PivotNodes)
		require.Equal(t, 5.0, hazErr.CycleWeight)

		err = checkLogPivotPair(40, 41, -1.0, -10.0, 5.0, -1.0)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, 5.0, hazErr.CycleWeight)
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

		// Reject negative probabilities (both diagonal and paired off-diagonal)
		require.ErrorAs(t, checkMaxProductScalarPivot(32, -0.1), &hazErr)
		require.ErrorAs(t, checkMaxProductPivotPair(30, 31, 0.5, -0.5, -0.5, 0.5), &hazErr)

		// C-14: Reject off-diagonal weights > 1.0 even when p01*p10 <= 1.0
		require.ErrorAs(t, checkMaxProductPivotPair(30, 31, 0.5, 2.0, 0.5, 0.5), &hazErr)
		require.ErrorAs(t, checkMaxProductPivotPair(30, 31, 0.5, 0.5, 2.0, 0.5), &hazErr)
	})

	t.Run("rejectsNaNInAllGuards", func(t *testing.T) {
		nan := math.NaN()
		var negErr *NegativeCycleError
		require.ErrorAs(t, checkTropicalMinPlusScalarPivot(1, nan), &negErr)
		require.ErrorAs(t, checkTropicalMinPlusPivotPair(1, 2, nan, 1.0, 1.0, 0.0), &negErr)
		require.ErrorAs(t, checkTropicalMinPlusPivotPair(1, 2, 0.0, nan, 1.0, 0.0), &negErr)

		var hazErr *CycleHazardError
		require.ErrorAs(t, checkTropicalMaxPlusScalarPivot(1, nan), &hazErr)
		require.ErrorAs(t, checkTropicalMaxPlusPivotPair(1, 2, 0.0, nan, -1.0, 0.0), &hazErr)

		require.ErrorAs(t, checkMaxProductScalarPivot(1, nan), &hazErr)
		require.ErrorAs(t, checkMaxProductPivotPair(1, 2, 0.5, nan, 0.5, 0.5), &hazErr)

		require.ErrorAs(t, checkSumProductScalarPivot(1, nan), &hazErr)
		require.ErrorAs(t, checkSumProductPivotPair(1, 2, 0.2, nan, 0.2, 0.2), &hazErr)

		require.ErrorAs(t, checkLogScalarPivot(1, nan), &hazErr)
		require.ErrorAs(t, checkLogPivotPair(1, 2, -1.0, nan, -1.0, -1.0), &hazErr)
	})

	t.Run("sumProductAndLogConvergenceHazards", func(t *testing.T) {
		var hazErr *CycleHazardError
		require.ErrorAs(t, checkSumProductScalarPivot(1, 1.0), &hazErr)
		require.ErrorAs(t, checkSumProductScalarPivot(1, -0.1), &hazErr)
		require.ErrorAs(t, checkSumProductPivotPair(1, 2, 0.5, 0.5, 0.5, 0.5), &hazErr) // loop00 = 1.0
		require.NoError(t, checkSumProductPivotPair(1, 2, 0.2, 0.3, 0.3, 0.2))

		require.ErrorAs(t, checkLogScalarPivot(1, 0.0), &hazErr)
		require.ErrorAs(t, checkLogPivotPair(1, 2, -1.0, 0.0, 0.0, -1.0), &hazErr) // 2-cycle = 0.0
		require.NoError(t, checkLogPivotPair(1, 2, math.Inf(-1), -2.0, -2.0, math.Inf(-1)))
	})
}

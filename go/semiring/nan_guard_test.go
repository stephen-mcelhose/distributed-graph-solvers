package semiring_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func TestFloatSemirings_Star_MUST_not_return_finite_identity_for_NaN(t *testing.T) {
	nan := math.NaN()
	cases := []struct {
		name string
		got  float64
	}{
		{"TropicalMinPlus", (semiring.TropicalMinPlus{}).Star(nan)},
		{"TropicalMaxPlus", (semiring.TropicalMaxPlus{}).Star(nan)},
		{"MaxProduct", (semiring.MaxProduct{}).Star(nan)},
		{"SumProduct", (semiring.SumProduct{}).Star(nan)},
		{"Log", (semiring.Log{}).Star(nan)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.True(t, math.IsInf(tc.got, 0), "%s.Star(NaN) returned %v, expected ±Inf divergence sentinel", tc.name, tc.got)
		})
	}
}

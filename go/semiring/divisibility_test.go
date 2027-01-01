package semiring_test

import (
	"math"
	"math/big"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// drawSafePeriod draws uint64 values in [0, 1000] so lcm of up to 3 values
// never overflows uint64 (1000^3 = 1e9 << 1.84e19).
func drawSafePeriod(rt *rapid.T, label string) uint64 {
	return rapid.Uint64Range(0, 1000).Draw(rt, label)
}

func assertConwayStarSemiringLaws(t *testing.T, rig semiring.Semiring[uint64]) {
	t.Helper()
	rapid.Check(t, func(rt *rapid.T) {
		a := drawSafePeriod(rt, "a")
		b := drawSafePeriod(rt, "b")
		c := drawSafePeriod(rt, "c")

		// Additive commutative idempotent monoid
		require.Equal(rt, rig.Plus(rig.Plus(a, b), c), rig.Plus(a, rig.Plus(b, c)))
		require.Equal(rt, rig.Plus(a, b), rig.Plus(b, a))
		require.Equal(rt, rig.Plus(a, a), a)
		require.Equal(rt, rig.Plus(rig.Zero(), a), a)
		require.Equal(rt, rig.Plus(a, rig.Zero()), a)

		// Multiplicative commutative idempotent monoid
		require.Equal(rt, rig.Times(rig.Times(a, b), c), rig.Times(a, rig.Times(b, c)))
		require.Equal(rt, rig.Times(a, b), rig.Times(b, a))
		require.Equal(rt, rig.Times(a, a), a)
		require.Equal(rt, rig.Times(rig.One(), a), a)
		require.Equal(rt, rig.Times(a, rig.One()), a)

		// Multiplicative annihilation by Zero
		require.Equal(rt, rig.Times(rig.Zero(), a), rig.Zero())
		require.Equal(rt, rig.Times(a, rig.Zero()), rig.Zero())

		// Two-sided distributivity
		require.Equal(rt, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)))
		require.Equal(rt, rig.Times(rig.Plus(a, b), c), rig.Plus(rig.Times(a, c), rig.Times(b, c)))

		// Left and right Kleene-star unfolding
		st := rig.Star(a)
		require.Equal(rt, st, rig.Plus(rig.One(), rig.Times(a, st)))
		require.Equal(rt, st, rig.Plus(rig.One(), rig.Times(st, a)))

		// Conway sum-star: (a ⊕ b)* = a* ⊗ (b ⊗ a*)*
		lhsSum := rig.Star(rig.Plus(a, b))
		rhsSum := rig.Times(rig.Star(a), rig.Star(rig.Times(b, rig.Star(a))))
		require.Equal(rt, lhsSum, rhsSum)

		// Conway product-star: (a ⊗ b)* = 1 ⊕ a ⊗ (b ⊗ a)* ⊗ b
		lhsProd := rig.Star(rig.Times(a, b))
		rhsProd := rig.Plus(rig.One(), rig.Times(a, rig.Times(rig.Star(rig.Times(b, a)), b)))
		require.Equal(rt, lhsProd, rhsProd)
	})
}

func assertStar2x2FixedPoints(t *testing.T, rig semiring.Semiring[uint64]) {
	t.Helper()
	rapid.Check(t, func(rt *rapid.T) {
		d00 := drawSafePeriod(rt, "d00")
		d01 := drawSafePeriod(rt, "d01")
		d10 := drawSafePeriod(rt, "d10")
		d11 := drawSafePeriod(rt, "d11")

		s00, s01, s10, s11 := semiring.Star2x2(rig, d00, d01, d10, d11)

		// Left unfolding: D* = I ⊕ D ⊗ D*
		require.Equal(rt, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(d00, s00), rig.Times(d01, s10))))
		require.Equal(rt, s01, rig.Plus(rig.Times(d00, s01), rig.Times(d01, s11)))
		require.Equal(rt, s10, rig.Plus(rig.Times(d10, s00), rig.Times(d11, s10)))
		require.Equal(rt, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(d10, s01), rig.Times(d11, s11))))

		// Right unfolding: D* = I ⊕ D* ⊗ D
		require.Equal(rt, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(s00, d00), rig.Times(s01, d10))))
		require.Equal(rt, s01, rig.Plus(rig.Times(s00, d01), rig.Times(s01, d11)))
		require.Equal(rt, s10, rig.Plus(rig.Times(s10, d00), rig.Times(s11, d10)))
		require.Equal(rt, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(s10, d01), rig.Times(s11, d11))))
	})
}

func TestDivisibility_MUST_satisfy_conway_star_semiring_laws(t *testing.T) {
	assertConwayStarSemiringLaws(t, semiring.Divisibility{})
}

func TestDualDivisibility_MUST_satisfy_conway_star_semiring_laws(t *testing.T) {
	assertConwayStarSemiringLaws(t, semiring.DualDivisibility{})
}

func TestDivisibility_Star2x2_MUST_satisfy_left_and_right_fixed_points(t *testing.T) {
	assertStar2x2FixedPoints(t, semiring.Divisibility{})
}

func TestDualDivisibility_Star2x2_MUST_satisfy_left_and_right_fixed_points(t *testing.T) {
	assertStar2x2FixedPoints(t, semiring.DualDivisibility{})
}

func TestDivisibility_Product_MUST_satisfy_semiring_laws(t *testing.T) {
	rig := semiring.Product[uint64, uint64]{
		SemiringA: semiring.Divisibility{},
		SemiringB: semiring.DualDivisibility{},
	}

	rapid.Check(t, func(rt *rapid.T) {
		a := semiring.Tuple[uint64, uint64]{First: drawSafePeriod(rt, "a1"), Second: drawSafePeriod(rt, "a2")}
		b := semiring.Tuple[uint64, uint64]{First: drawSafePeriod(rt, "b1"), Second: drawSafePeriod(rt, "b2")}
		c := semiring.Tuple[uint64, uint64]{First: drawSafePeriod(rt, "c1"), Second: drawSafePeriod(rt, "c2")}

		require.Equal(rt, rig.Plus(rig.Plus(a, b), c), rig.Plus(a, rig.Plus(b, c)))
		require.Equal(rt, rig.Plus(a, b), rig.Plus(b, a))
		require.Equal(rt, rig.Times(rig.Times(a, b), c), rig.Times(a, rig.Times(b, c)))
		require.Equal(rt, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)))
		require.Equal(rt, rig.Star(a), rig.Plus(rig.One(), rig.Times(a, rig.Star(a))))
	})
}

func TestWillLCMOverflow_MUST_match_exact_uint64_overflow_boundary(t *testing.T) {
	maxU64 := new(big.Int).SetUint64(math.MaxUint64)

	rapid.Check(t, func(rt *rapid.T) {
		a := rapid.Uint64().Draw(rt, "a")
		b := rapid.Uint64().Draw(rt, "b")

		gotOverflow := semiring.WillLCMOverflow(a, b)

		if a == 0 || b == 0 {
			require.False(rt, gotOverflow)
			return
		}
		ba := new(big.Int).SetUint64(a)
		bb := new(big.Int).SetUint64(b)
		g := new(big.Int).GCD(nil, nil, ba, bb)
		lcm := new(big.Int).Mul(new(big.Int).Quo(ba, g), bb)
		wantOverflow := lcm.Cmp(maxU64) > 0
		require.Equal(rt, wantOverflow, gotOverflow, "a=%d b=%d", a, b)
	})

	// Explicit boundary cases: shared factor prevents overflow even when a*b > MaxUint64.
	require.False(t, semiring.WillLCMOverflow(0, math.MaxUint64))
	require.False(t, semiring.WillLCMOverflow(math.MaxUint64, 0))
	require.False(t, semiring.WillLCMOverflow(math.MaxUint64, 1))
	require.False(t, semiring.WillLCMOverflow(math.MaxUint64, math.MaxUint64))
	require.True(t, semiring.WillLCMOverflow(math.MaxUint64, math.MaxUint64-1))
}

func TestMacroHyperperiodOverflows_MUST_detect_global_uint64_lcm_overflow(t *testing.T) {
	maxU64 := new(big.Int).SetUint64(math.MaxUint64)

	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(0, 8).Draw(rt, "n")
		periods := make([]uint64, n)
		for i := range n {
			// Mix small periods, zeros, and large uint64 values to exercise both overflow and non-overflow.
			if rapid.Bool().Draw(rt, "large") {
				periods[i] = rapid.Uint64().Draw(rt, "p_large")
			} else {
				periods[i] = rapid.Uint64Range(0, 1000).Draw(rt, "p_small")
			}
		}

		// Exact arbitrary-precision lcm of all non-zero periods.
		acc := big.NewInt(1)
		for _, p := range periods {
			if p == 0 {
				continue
			}
			bp := new(big.Int).SetUint64(p)
			g := new(big.Int).GCD(nil, nil, acc, bp)
			acc = new(big.Int).Mul(new(big.Int).Quo(acc, g), bp)
		}
		wantOverflow := acc.Cmp(maxU64) > 0
		require.Equal(rt, wantOverflow, semiring.MacroHyperperiodOverflows(periods...), "periods=%v", periods)
	})

	// 3-way overflow where every pair fits in uint64: 10^7, 10^7+1, 10^7+3 are pairwise coprime
	// with pairwise lcm ~10^14 < MaxUint64 (~1.84e19), but 3-way lcm ~10^21 > MaxUint64.
	require.False(t, semiring.WillLCMOverflow(10_000_000, 10_000_001))
	require.False(t, semiring.WillLCMOverflow(10_000_000, 10_000_003))
	require.False(t, semiring.WillLCMOverflow(10_000_001, 10_000_003))
	require.True(t, semiring.MacroHyperperiodOverflows(10_000_000, 10_000_001, 10_000_003))

	// Empty and zero-only slices never overflow.
	require.False(t, semiring.MacroHyperperiodOverflows())
	require.False(t, semiring.MacroHyperperiodOverflows(0, 0, math.MaxUint64))
}

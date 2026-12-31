package semiring_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func drawShortLex(t *rapid.T, name string) string {
	if rapid.Bool().Draw(t, name+"_zero") {
		return (semiring.ShortLex{}).Zero()
	}
	n := rapid.IntRange(0, 4).Draw(t, name+"_len")
	out := ""
	for i := range n {
		tok := rapid.Int64Range(0, 20).Draw(t, name+"_tok")
		_ = i
		out += semiring.EncodeShortLexToken(tok)
	}
	return out
}

func TestShortLex_MUST_satisfy_star_semiring_axioms_and_distributivity(t *testing.T) {
	rig := semiring.ShortLex{}

	rapid.Check(t, func(rt *rapid.T) {
		a := drawShortLex(rt, "a")
		b := drawShortLex(rt, "b")
		c := drawShortLex(rt, "c")

		// Additive monoid + commutativity + idempotence
		require.Equal(rt, rig.Plus(a, rig.Plus(b, c)), rig.Plus(rig.Plus(a, b), c), "Plus associativity")
		require.Equal(rt, rig.Plus(a, b), rig.Plus(b, a), "Plus commutativity")
		require.Equal(rt, a, rig.Plus(a, rig.Zero()), "Plus identity")
		require.Equal(rt, a, rig.Plus(a, a), "Plus idempotence")

		// Multiplicative monoid + zero annihilation
		require.Equal(rt, rig.Times(a, rig.Times(b, c)), rig.Times(rig.Times(a, b), c), "Times associativity")
		require.Equal(rt, a, rig.Times(a, rig.One()), "Times right identity")
		require.Equal(rt, a, rig.Times(rig.One(), a), "Times left identity")
		require.Equal(rt, rig.Zero(), rig.Times(a, rig.Zero()), "Times right annihilation")
		require.Equal(rt, rig.Zero(), rig.Times(rig.Zero(), a), "Times left annihilation")

		// Left & right distributivity (compatible monoid order!)
		require.Equal(rt, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)), "left distributivity")
		require.Equal(rt, rig.Times(rig.Plus(a, b), c), rig.Plus(rig.Times(a, c), rig.Times(b, c)), "right distributivity")

		// Kleene star fixed-point axiom: a* = 1 ⊕ (a ⊗ a*) = 1 ⊕ (a* ⊗ a)
		aStar := rig.Star(a)
		require.Equal(rt, aStar, rig.Plus(rig.One(), rig.Times(a, aStar)), "left star axiom")
		require.Equal(rt, aStar, rig.Plus(rig.One(), rig.Times(aStar, a)), "right star axiom")
	})
}

func TestShortLex_LexicographicTropicalMinPlus_MUST_distribute(t *testing.T) {
	rig := semiring.Lexicographic[float64, string]{
		SemiringA: semiring.TropicalMinPlus{},
		SemiringB: semiring.ShortLex{},
	}

	drawTuple := func(rt *rapid.T, name string) semiring.Tuple[float64, string] {
		if rapid.Bool().Draw(rt, name+"_zero") {
			return rig.Zero()
		}
		w := float64(rapid.IntRange(0, 10).Draw(rt, name+"_w"))
		p := drawShortLex(rt, name+"_p")
		if p == (semiring.ShortLex{}).Zero() {
			p = ""
		}
		return semiring.Tuple[float64, string]{First: w, Second: p}
	}

	rapid.Check(t, func(rt *rapid.T) {
		a := drawTuple(rt, "a")
		b := drawTuple(rt, "b")
		c := drawTuple(rt, "c")

		require.Equal(rt, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)), "left distributivity")
		require.Equal(rt, rig.Times(rig.Plus(a, b), c), rig.Plus(rig.Times(a, c), rig.Times(b, c)), "right distributivity")
	})
}

func TestShortLex_TokenCodec_MUST_roundtrip_and_reject_malformed(t *testing.T) {
	ids := []int64{-42, -1, 0, 1, 42, 999999}
	encoded := ""
	for _, id := range ids {
		encoded += semiring.EncodeShortLexToken(id)
	}
	got, err := semiring.DecodeShortLexTokens(encoded)
	require.NoError(t, err)
	require.Equal(t, ids, got)
	require.True(t, semiring.EncodeShortLexToken(-1) < semiring.EncodeShortLexToken(0),
		"signed token encoding must preserve -1 < 0 lexicographically")

	empty, err := semiring.DecodeShortLexTokens("")
	require.NoError(t, err)
	require.Empty(t, empty)

	_, err = semiring.DecodeShortLexTokens((semiring.ShortLex{}).Zero())
	require.Error(t, err)
	_, err = semiring.DecodeShortLexTokens("short")
	require.Error(t, err)
	_, err = semiring.DecodeShortLexTokens("zzzzzzzzzzzzzzzz")
	require.Error(t, err)
}

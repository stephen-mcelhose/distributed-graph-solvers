package semiring

import (
	"fmt"
	"strconv"
)

// ShortLexTokenWidth is the fixed byte width of each zero-padded hex token
// produced by EncodeShortLexToken so every hop has identical string length.
const ShortLexTokenWidth = 16

// ShortLex is the idempotent, selective star-semiring over finite strings
// ordered by shortlex (shorter string wins; equal-length ties break lexicographically):
//   - Addition (⊕):       min_shortlex(a, b)
//   - Multiplication (⊗): string concatenation a + b ("∅" annihilates)
//   - Zero (0):           "∅" (absent / unreachable)
//   - One (1):            ""  (empty sequence ε)
//   - Star (a*):          ""  (since len("") = 0 <= len(a) for all a)
//
// Because shortlex is a compatible monoid well-order on Σ*, concatenation
// distributes over min_shortlex on both left and right for all strings of any
// length over any alphabet Σ not containing the sentinel "∅" (e.g., ASCII or
// fixed-width hex tokens from EncodeShortLexToken).
//
// References:
//   - Sims, C. C. (1994), Computation with Finitely Presented Groups,
//     https://doi.org/10.1017/CBO9780511574702
//   - Overview: https://en.wikipedia.org/wiki/Shortlex_order
//   - Mohri, M. (2002), Semiring Frameworks and Algorithms for Shortest-Distance
//     Problems, https://doi.org/10.25596/jalc-2002-321
//   - Green, Karvounarakis, Tannen (2007), Provenance Semirings,
//     https://doi.org/10.1145/1265530.1265535
//
// Composed as the secondary rig of Lexicographic[A, string] with any cancellative
// primary rig A (e.g., TropicalMinPlus or TropicalMaxPlus), ShortLex extracts a
// single winning path witness in O(V) space — a selective single-witness
// projection of Regexp / Provenance.
type ShortLex struct{}

// Zero returns the unreachable sentinel "∅".
func (ShortLex) Zero() string { return "∅" }

// One returns the empty sequence "".
func (ShortLex) One() string { return "" }

// Plus returns the shortlex minimum of a and b ("∅" is the additive identity).
func (s ShortLex) Plus(a, b string) string {
	if a == s.Zero() {
		return b
	}
	if b == s.Zero() {
		return a
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return a
		}
		return b
	}
	if a <= b {
		return a
	}
	return b
}

// Times concatenates a and b, annihilating if either operand is Zero().
func (s ShortLex) Times(a, b string) string {
	if a == s.Zero() || b == s.Zero() {
		return s.Zero()
	}
	return a + b
}

// Star returns the empty sequence "" unconditionally, since len("") == 0 <= len(a)
// for every string a ∈ Σ*.
func (ShortLex) Star(string) string { return "" }

// EncodeShortLexToken encodes a signed int64 identifier as a fixed-width 16-char
// zero-padded lowercase hex token (biasing the sign bit via XOR 1<<63) so
// equal-hop paths have equal byte length and lexicographic string comparison
// matches true signed int64 order (including negative IDs).
func EncodeShortLexToken(id int64) string {
	return fmt.Sprintf("%016x", uint64(id)^(1<<63))
}

// DecodeShortLexTokens decodes a ShortLex concatenation of fixed-width tokens
// produced by EncodeShortLexToken back into their signed int64 sequence.
func DecodeShortLexTokens(encoded string) ([]int64, error) {
	if encoded == (ShortLex{}).Zero() {
		return nil, fmt.Errorf("cannot decode unreachable ShortLex sentinel %q", encoded)
	}
	if len(encoded)%ShortLexTokenWidth != 0 {
		return nil, fmt.Errorf("invalid ShortLex token length %d (must be multiple of %d)", len(encoded), ShortLexTokenWidth)
	}
	count := len(encoded) / ShortLexTokenWidth
	out := make([]int64, count)
	for i := range count {
		chunk := encoded[i*ShortLexTokenWidth : (i+1)*ShortLexTokenWidth]
		v, err := strconv.ParseUint(chunk, 16, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid ShortLex hex token %q at index %d: %w", chunk, i, err)
		}
		out[i] = int64(v ^ (1 << 63))
	}
	return out, nil
}

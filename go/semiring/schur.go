package semiring

// Star2x2 computes the exact 2x2 Kleene closure matrix D* generically over any Semiring[T].
//
// Given:
//
//	D = [ d00  d01 ]
//	    [ d10  d11 ]
//
// It eliminates d11 first and then d00 to produce D* = [ s00 s01 ; s10 s11 ]:
//
//	star11 = d11*
//	s00    = (d00 ⊕ (d01 ⊗ star11 ⊗ d10))*
//	s01    = s00 ⊗ d01 ⊗ star11
//	s10    = star11 ⊗ d10 ⊗ s00
//	s11    = star11 ⊕ (s10 ⊗ d01 ⊗ star11)
//
// This formula requires no commutativity of ⊗ or idempotency of ⊕, so it is exact
// for both idempotent (Tropical, Boolean, Bottleneck) and non-idempotent (LinearField,
// SumProduct, Log) closed semirings.
//
// rig must be non-nil; passing a nil Semiring panics.
func Star2x2[T any](rig Semiring[T], d00, d01, d10, d11 T) (s00, s01, s10, s11 T) {
	star11 := rig.Star(d11)

	d01Star11 := rig.Times(d01, star11)
	loop00 := rig.Plus(d00, rig.Times(d01Star11, d10))
	s00 = rig.Star(loop00)

	s01 = rig.Times(s00, d01Star11)
	s10 = rig.Times(star11, rig.Times(d10, s00))
	s11 = rig.Plus(star11, rig.Times(s10, d01Star11))

	return s00, s01, s10, s11
}

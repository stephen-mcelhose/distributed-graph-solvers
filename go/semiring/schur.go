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
func Star2x2[T any](s Semiring[T], d00, d01, d10, d11 T) (s00, s01, s10, s11 T) {
	star11 := s.Star(d11)

	d01Star11 := s.Times(d01, star11)
	loop00 := s.Plus(d00, s.Times(d01Star11, d10))
	s00 = s.Star(loop00)

	s01 = s.Times(s00, d01Star11)
	s10 = s.Times(star11, s.Times(d10, s00))
	s11 = s.Plus(star11, s.Times(s10, d01Star11))

	return s00, s01, s10, s11
}

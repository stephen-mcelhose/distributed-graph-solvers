package semiring

// DualValue carries a primary path weight alongside a coupled first-order derivative
// or secondary measurement (representing k + d*ε in the dual-number / split-extension
// star-semiring K[ε]/(ε^2)).
// Comparable whenever T is comparable, so it works directly with go/reducer/compose.go
// and ReduceSemiringAcrossSubdomains.
type DualValue[T comparable] struct {
	Primary    T
	Derivative T
}

// Dual wraps any base Semiring[T] (commutative or non-commutative) to carry a primary
// path weight and one coupled derivative/measurement channel in a single elimination pass
// (K[ε]/(ε^2)):
//   - Addition (⊕): (k1 ⊕ k2, d1 ⊕ d2)
//   - Multiplication (⊗): (k1 ⊗ k2, (k1 ⊗ d2) ⊕ (d1 ⊗ k2))
//   - Kleene Star (a*): (k*, k* ⊗ d ⊗ k*)
//
// Passing Dual[T] through ReduceSemiringToCapturingStates performs forward-mode
// automatic differentiation over arbitrary star-semirings in one pass.
// Base must be non-nil; calling methods on a zero-value Dual[T]{} panics.
type Dual[T comparable] struct {
	Base Semiring[T]
}

// Plus adds primary and derivative channels componentwise via Base.Plus.
func (rig Dual[T]) Plus(a, b DualValue[T]) DualValue[T] {
	return DualValue[T]{
		Primary:    rig.Base.Plus(a.Primary, b.Primary),
		Derivative: rig.Base.Plus(a.Derivative, b.Derivative),
	}
}

// Times multiplies two dual values using the non-commutative Leibniz product rule.
func (rig Dual[T]) Times(a, b DualValue[T]) DualValue[T] {
	return DualValue[T]{
		Primary: rig.Base.Times(a.Primary, b.Primary),
		Derivative: rig.Base.Plus(
			rig.Base.Times(a.Primary, b.Derivative),
			rig.Base.Times(a.Derivative, b.Primary),
		),
	}
}

// Zero returns (Base.Zero(), Base.Zero()).
func (rig Dual[T]) Zero() DualValue[T] {
	zero := rig.Base.Zero()
	return DualValue[T]{Primary: zero, Derivative: zero}
}

// One returns (Base.One(), Base.Zero()).
func (rig Dual[T]) One() DualValue[T] {
	return DualValue[T]{Primary: rig.Base.One(), Derivative: rig.Base.Zero()}
}

// Star computes (k*, k* ⊗ d ⊗ k*), short-circuiting d == Base.Zero() when k* is not NaN
// so +Inf overflow in k* never produces 0 * +Inf = NaN while genuine NaN divergence propagates.
func (rig Dual[T]) Star(a DualValue[T]) DualValue[T] {
	kStar := rig.Base.Star(a.Primary)
	zero := rig.Base.Zero()
	if kStar == kStar && a.Derivative == zero {
		return DualValue[T]{Primary: kStar, Derivative: zero}
	}
	return DualValue[T]{
		Primary:    kStar,
		Derivative: rig.Base.Times(rig.Base.Times(kStar, a.Derivative), kStar),
	}
}

// VectorDual4Value represents k + sum_{i=0..3} d_i * ε_i in K[ε_0..ε_3]/(ε_i*ε_j = 0).
// Fixed-size [4]T keeps values comparable and zero-allocation.
type VectorDual4Value[T comparable] struct {
	Primary     T
	Derivatives [4]T
}

// VectorDual4 wraps any base Semiring[T] to carry four simultaneous first-order
// derivative or measurement channels while sharing a single Base.Star evaluation per pivot.
// Base must be non-nil; calling methods on a zero-value VectorDual4[T]{} panics.
type VectorDual4[T comparable] struct {
	Base Semiring[T]
}

// Plus adds primary and all four derivative channels componentwise via Base.Plus.
func (rig VectorDual4[T]) Plus(a, b VectorDual4Value[T]) VectorDual4Value[T] {
	var derivs [4]T
	for i := range 4 {
		derivs[i] = rig.Base.Plus(a.Derivatives[i], b.Derivatives[i])
	}
	return VectorDual4Value[T]{
		Primary:     rig.Base.Plus(a.Primary, b.Primary),
		Derivatives: derivs,
	}
}

// Times multiplies two VectorDual4 values using the Leibniz rule on each channel.
func (rig VectorDual4[T]) Times(a, b VectorDual4Value[T]) VectorDual4Value[T] {
	var derivs [4]T
	for i := range 4 {
		derivs[i] = rig.Base.Plus(
			rig.Base.Times(a.Primary, b.Derivatives[i]),
			rig.Base.Times(a.Derivatives[i], b.Primary),
		)
	}
	return VectorDual4Value[T]{
		Primary:     rig.Base.Times(a.Primary, b.Primary),
		Derivatives: derivs,
	}
}

// Zero returns (Base.Zero(), [Base.Zero(), ...]).
func (rig VectorDual4[T]) Zero() VectorDual4Value[T] {
	zero := rig.Base.Zero()
	return VectorDual4Value[T]{
		Primary:     zero,
		Derivatives: [4]T{zero, zero, zero, zero},
	}
}

// One returns (Base.One(), [Base.Zero(), ...]).
func (rig VectorDual4[T]) One() VectorDual4Value[T] {
	zero := rig.Base.Zero()
	return VectorDual4Value[T]{
		Primary:     rig.Base.One(),
		Derivatives: [4]T{zero, zero, zero, zero},
	}
}

// Star computes Base.Star(a.Primary) once and applies k* ⊗ d_i ⊗ k* across all four channels.
func (rig VectorDual4[T]) Star(a VectorDual4Value[T]) VectorDual4Value[T] {
	kStar := rig.Base.Star(a.Primary)
	zero := rig.Base.Zero()
	notNaN := kStar == kStar
	var derivs [4]T
	for i := range 4 {
		if notNaN && a.Derivatives[i] == zero {
			derivs[i] = zero
			continue
		}
		derivs[i] = rig.Base.Times(rig.Base.Times(kStar, a.Derivatives[i]), kStar)
	}
	return VectorDual4Value[T]{
		Primary:     kStar,
		Derivatives: derivs,
	}
}

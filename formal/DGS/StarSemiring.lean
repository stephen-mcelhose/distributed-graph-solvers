/-
Certifies: `go/semiring/semiring.go` (`Semiring[T]`) and `go/reducer/guards.go` (`SemiringGuard[T]`).

Defines the `StarSemiring` typeclass with programmer-friendly operation and law names,
including an explicit `isConvergent` guard predicate mirroring `go/reducer/guards.go`.
-/

namespace DGS

/--
A `StarSemiring` supplies the five scalar operations used by our generic elimination engine
(`zero`, `one`, `plus`, `times`, `star`) together with a convergence guard `isConvergent`
matching `go/reducer/guards.go`.

Note: we intentionally do NOT assume `plus` is idempotent (`a ⊕ a = a`) or `times` is
commutative (`a ⊗ b = b ⊗ a`), so every theorem proved over `StarSemiring` holds uniformly
for `LinearField`, `SumProduct`, `TropicalMinPlus`, `Bottleneck`, `Boolean`, `Regexp`, and
`Provenance`.
-/
structure StarSemiring (α : Type u) where
  zero : α
  one : α
  plus : α → α → α
  times : α → α → α
  star : α → α
  isConvergent : α → Prop
  plus_assoc : ∀ a b c : α, plus (plus a b) c = plus a (plus b c)
  plus_comm : ∀ a b : α, plus a b = plus b a
  zero_plus : ∀ a : α, plus zero a = a
  plus_zero : ∀ a : α, plus a zero = a
  times_assoc : ∀ a b c : α, times (times a b) c = times a (times b c)
  one_times : ∀ a : α, times one a = a
  times_one : ∀ a : α, times a one = a
  zero_times : ∀ a : α, times zero a = zero
  times_zero : ∀ a : α, times a zero = zero
  times_distributes_left : ∀ a b c : α, times a (plus b c) = plus (times a b) (times a c)
  times_distributes_right : ∀ a b c : α, times (plus a b) c = plus (times a c) (times b c)
  star_unfolds_left : ∀ a : α, isConvergent a → star a = plus one (times a (star a))
  star_unfolds_right : ∀ a : α, isConvergent a → star a = plus one (times (star a) a)

end DGS

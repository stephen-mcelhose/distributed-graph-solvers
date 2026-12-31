/-
Certifies: `go/semiring/semiring.go` (`Semiring[T]`) and `go/reducer/guards.go` (`SemiringGuard[T]`).

Defines:
  1. `StarSemiring`: the five scalar operations (`zero`, `one`, `plus`, `times`, `star`) plus
     an explicit `isConvergent` guard predicate mirroring `go/reducer/guards.go`.
  2. `ConwayStarSemiring`: extends `StarSemiring` with Conway's sum-star and product-star laws
     (`(a ⊕ b)* = a* ⊗ (b ⊗ a*)*`, `(a ⊗ b)* = 1 ⊕ a ⊗ (b ⊗ a)* ⊗ b`), which are mathematically
     required for elimination-order invariance (`BlockElimination.lean`).
  3. `StarSemiring.toMathlibSemiring`: bridges our explicit `StarSemiring` structure into
     Mathlib's `Semiring` typeclass so matrix theorems in `ScatterGather.lean` apply directly.
-/
import Mathlib.Algebra.Ring.Defs

universe u

namespace DGS

/--
Classical math: **Closed / Star-Semiring (Star-Rig)** (Lehmann 1977; Mohri 2002).
A `StarSemiring` supplies the five scalar operations used by our generic elimination engine
(`zero`, `one`, `plus`, `times`, `star`) together with a convergence guard `isConvergent`
matching `go/reducer/guards.go`.

We intentionally do NOT assume `plus` is idempotent (`a ⊕ a = a`) or `times` is commutative
(`a ⊗ b = b ⊗ a`), so every theorem proved over `StarSemiring` holds for any valid instance
(see `SemiringCatalog.lean` for instantiated types; per `C-15`, Go `Regexp` satisfies these
laws modulo regular-language equivalence, while Go `Provenance` with `Star("1") = "1"` is
a `StarSemiring` only under idempotent/absorptive provenance semantics and an acyclic semiring
for non-idempotent bag polynomials `ℕ[X]`).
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

/--
Classical math: **Conway Semiring** (Conway 1971 — sum-star & product-star axioms).
A `ConwayStarSemiring` adds Conway's sum-star and product-star identities on top of
`StarSemiring`. Together with convergence (`hAllConv : ∀ x, c.isConvergent x`), these two
axioms are required to prove that eliminating internal nodes `p1` then `p0` yields the same
reduced matrix as eliminating `p0` then `p1` (`eliminate_one_node_is_order_invariant`).
-/
structure ConwayStarSemiring (α : Type u) extends StarSemiring α where
  star_sum : ∀ a b : α,
    star (plus a b) = times (star a) (star (times b (star a)))
  star_product : ∀ a b : α,
    star (times a b) = plus one (times a (times (star (times b a)) b))

/--
Bridge from any `DGS.StarSemiring α` to Mathlib's `Semiring α`, ensuring matrix block theorems
proved over `[Semiring R]` (such as `ScatterGather.lean`) apply directly to our semirings.
-/
@[instance_reducible]
def StarSemiring.toMathlibSemiring {α : Type u} (s : StarSemiring α) : Semiring α :=
  letI : Zero α := ⟨s.zero⟩
  letI : Add α := ⟨s.plus⟩
  { zero := s.zero
    one := s.one
    add := s.plus
    mul := s.times
    add_assoc := s.plus_assoc
    zero_add := s.zero_plus
    add_zero := s.plus_zero
    add_comm := s.plus_comm
    nsmul := nsmulRec
    nsmul_zero := fun _ => rfl
    nsmul_succ := fun _ _ => rfl
    mul_assoc := s.times_assoc
    one_mul := s.one_times
    mul_one := s.times_one
    zero_mul := s.zero_times
    mul_zero := s.times_zero
    left_distrib := s.times_distributes_left
    right_distrib := s.times_distributes_right }

end DGS

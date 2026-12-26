/-
Certifies:
  - `go/semiring/boolean.go` (`Boolean`)
  - `go/semiring/field.go` (`LinearField`, exact rational model `ℚ`)
  - `go/semiring/tropical.go` (`TropicalMinPlus`, `TropicalMaxPlus`)
  - `go/semiring/bottleneck.go` (`Bottleneck`)
  - `go/semiring/maxproduct.go` (`MaxProduct`)
  - `go/semiring/sumproduct.go` (`SumProduct`, `ℚ≥0` guarded by `a < 1`)
  - `go/semiring/expectation.go` (`Expectation`, first-order dual numbers over `ℚ≥0 × ℚ`)
  - `go/semiring/divisibility.go` (`Divisibility` `(ℕ, gcd, lcm)` and `DualDivisibility` `(ℕ, lcm, gcd)`)
  - `go/semiring/product.go` (`Product[A, B]`)
  - `go/semiring/lexicographic.go` (`Lexicographic[TropicalMinPlus, TropicalMinPlus]` positive
    instance + actual left-distributivity failure proof for `Lexicographic[Bottleneck, B]`)
-/
import Mathlib.Data.Nat.GCD.Basic
import Mathlib.Data.Nat.Factorization.Basic
import Mathlib.Data.Rat.Defs
import Mathlib.Tactic.Ring
import Mathlib.Tactic.FieldSimp
import Mathlib.Tactic.Linarith
import Mathlib.Tactic.NormNum
import DGS.StarSemiring

namespace DGS

-- ============================================================================
-- 1. Boolean Reachability (`go/semiring/boolean.go`)
-- ============================================================================

/-- `Boolean` reachability semiring: `(Bool, ||, &&, false, true, _ => true)`. -/
def booleanReachability : StarSemiring Bool where
  zero := false
  one := true
  plus := (· || ·)
  times := (· && ·)
  star := fun _ => true
  isConvergent := fun _ => True
  plus_assoc := by decide
  plus_comm := by decide
  zero_plus := by decide
  plus_zero := by decide
  times_assoc := by decide
  one_times := by decide
  times_one := by decide
  zero_times := by decide
  times_zero := by decide
  times_distributes_left := by decide
  times_distributes_right := by decide
  star_unfolds_left := by decide
  star_unfolds_right := by decide

/-- `Boolean` is also a `ConwayStarSemiring` (order-invariant elimination). -/
def booleanConway : ConwayStarSemiring Bool where
  toStarSemiring := booleanReachability
  star_sum := by decide
  star_product := by decide

-- ============================================================================
-- 2. Exact Rational Linear Field (`go/semiring/field.go`)
-- ============================================================================

/-- `LinearField` exact rational model: `(ℚ, +, *, 0, 1, a => (1 - a)⁻¹)` guarded by `a ≠ 1`. -/
def exactRationalField : StarSemiring ℚ where
  zero := 0
  one := 1
  plus := (· + ·)
  times := (· * ·)
  star := fun a => (1 - a)⁻¹
  isConvergent := fun a => a ≠ 1
  plus_assoc := fun _ _ _ => by ring
  plus_comm := fun _ _ => by ring
  zero_plus := fun _ => by ring
  plus_zero := fun _ => by ring
  times_assoc := fun _ _ _ => by ring
  one_times := fun _ => by ring
  times_one := fun _ => by ring
  zero_times := fun _ => by ring
  times_zero := fun _ => by ring
  times_distributes_left := fun _ _ _ => by ring
  times_distributes_right := fun _ _ _ => by ring
  star_unfolds_left := fun a ha => by
    have h : (1 : ℚ) - a ≠ 0 := sub_ne_zero.mpr (Ne.symm ha)
    field_simp [h]
    ring
  star_unfolds_right := fun a ha => by
    have h : (1 : ℚ) - a ≠ 0 := sub_ne_zero.mpr (Ne.symm ha)
    field_simp [h]
    ring

-- ============================================================================
-- 3. Tropical Min-Plus & Max-Plus (`go/semiring/tropical.go`)
-- ============================================================================

/-- Exact tropical min-plus value: either `+∞` (`posInf`, unreachable) or a finite rational cost. -/
inductive TropicalMinPlusValue where
  | posInf : TropicalMinPlusValue
  | finite : ℚ → TropicalMinPlusValue
  deriving DecidableEq, Repr

/-- `TropicalMinPlus.Plus`: minimum cost (`posInf` is the additive identity). -/
def TropicalMinPlusValue.minCost :
    TropicalMinPlusValue → TropicalMinPlusValue → TropicalMinPlusValue
  | .posInf, b => b
  | a, .posInf => a
  | .finite x, .finite y => .finite (min x y)

/-- `TropicalMinPlus.Times`: sequential cost addition (`posInf` absorbs). -/
def TropicalMinPlusValue.addCost :
    TropicalMinPlusValue → TropicalMinPlusValue → TropicalMinPlusValue
  | .posInf, _ => .posInf
  | _, .posInf => .posInf
  | .finite x, .finite y => .finite (x + y)

/-- Guard contract for `TropicalMinPlus` (`go/reducer/guards.go:TropicalMinPlusGuard`): `a ≥ 0`. -/
def TropicalMinPlusValue.isNonNegative : TropicalMinPlusValue → Prop
  | .posInf => True
  | .finite x => 0 ≤ x

private theorem rat_add_min_left (x y z : ℚ) : x + min y z = min (x + y) (x + z) := by
  by_cases h : y ≤ z
  · rw [min_eq_left h, min_eq_left (by linarith)]
  · have h' : z ≤ y := le_of_not_ge h
    rw [min_eq_right h', min_eq_right (by linarith)]

private theorem rat_add_min_right (x y z : ℚ) : min x y + z = min (x + z) (y + z) := by
  by_cases h : x ≤ y
  · rw [min_eq_left h, min_eq_left (by linarith)]
  · have h' : y ≤ x := le_of_not_ge h
    rw [min_eq_right h', min_eq_right (by linarith)]

private theorem rat_add_max_left (x y z : ℚ) : x + max y z = max (x + y) (x + z) := by
  by_cases h : y ≤ z
  · rw [max_eq_right h, max_eq_right (by linarith)]
  · have h' : z ≤ y := le_of_not_ge h
    rw [max_eq_left h', max_eq_left (by linarith)]

private theorem rat_add_max_right (x y z : ℚ) : max x y + z = max (x + z) (y + z) := by
  by_cases h : x ≤ y
  · rw [max_eq_right h, max_eq_right (by linarith)]
  · have h' : y ≤ x := le_of_not_ge h
    rw [max_eq_left h', max_eq_left (by linarith)]

/-- `TropicalMinPlus` exact rational model: `(min, +, +∞, 0, a => 0)` guarded by `a ≥ 0`. -/
def tropicalMinPlus : StarSemiring TropicalMinPlusValue where
  zero := .posInf
  one := .finite 0
  plus := TropicalMinPlusValue.minCost
  times := TropicalMinPlusValue.addCost
  star := fun _ => .finite 0
  isConvergent := TropicalMinPlusValue.isNonNegative
  plus_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [TropicalMinPlusValue.minCost, min_assoc]
  plus_comm := fun a b => by
    cases a <;> cases b <;> simp [TropicalMinPlusValue.minCost, min_comm]
  zero_plus := fun a => by cases a <;> rfl
  plus_zero := fun a => by cases a <;> rfl
  times_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [TropicalMinPlusValue.addCost, add_assoc]
  one_times := fun a => by cases a <;> simp [TropicalMinPlusValue.addCost]
  times_one := fun a => by cases a <;> simp [TropicalMinPlusValue.addCost]
  zero_times := fun a => by cases a <;> rfl
  times_zero := fun a => by cases a <;> rfl
  times_distributes_left := fun a b c => by
    cases a <;> cases b <;> cases c <;>
      simp [TropicalMinPlusValue.addCost, TropicalMinPlusValue.minCost, rat_add_min_left]
  times_distributes_right := fun a b c => by
    cases a <;> cases b <;> cases c <;>
      simp [TropicalMinPlusValue.addCost, TropicalMinPlusValue.minCost, rat_add_min_right]
  star_unfolds_left := fun a ha => by
    cases a with
    | posInf => rfl
    | finite x =>
      simp only [TropicalMinPlusValue.addCost, TropicalMinPlusValue.minCost, add_zero,
                 TropicalMinPlusValue.finite.injEq]
      exact (min_eq_left ha).symm
  star_unfolds_right := fun a ha => by
    cases a with
    | posInf => rfl
    | finite x =>
      simp only [TropicalMinPlusValue.addCost, TropicalMinPlusValue.minCost, zero_add,
                 TropicalMinPlusValue.finite.injEq]
      exact (min_eq_left ha).symm

/-- Exact tropical max-plus value: either `-∞` (`negInf`, unreachable) or a finite rational weight. -/
inductive TropicalMaxPlusValue where
  | negInf : TropicalMaxPlusValue
  | finite : ℚ → TropicalMaxPlusValue
  deriving DecidableEq, Repr

/-- `TropicalMaxPlus.Plus`: maximum path weight (`negInf` is the additive identity). -/
def TropicalMaxPlusValue.maxWeight :
    TropicalMaxPlusValue → TropicalMaxPlusValue → TropicalMaxPlusValue
  | .negInf, b => b
  | a, .negInf => a
  | .finite x, .finite y => .finite (max x y)

/-- `TropicalMaxPlus.Times`: sequential weight addition (`negInf` absorbs). -/
def TropicalMaxPlusValue.addWeight :
    TropicalMaxPlusValue → TropicalMaxPlusValue → TropicalMaxPlusValue
  | .negInf, _ => .negInf
  | _, .negInf => .negInf
  | .finite x, .finite y => .finite (x + y)

/-- Guard contract for `TropicalMaxPlus` (`go/reducer/guards.go:TropicalMaxPlusGuard`): `a ≤ 0`. -/
def TropicalMaxPlusValue.isNonPositive : TropicalMaxPlusValue → Prop
  | .negInf => True
  | .finite x => x ≤ 0

/-- `TropicalMaxPlus` exact rational model: `(max, +, -∞, 0, a => 0)` guarded by `a ≤ 0`. -/
def tropicalMaxPlus : StarSemiring TropicalMaxPlusValue where
  zero := .negInf
  one := .finite 0
  plus := TropicalMaxPlusValue.maxWeight
  times := TropicalMaxPlusValue.addWeight
  star := fun _ => .finite 0
  isConvergent := TropicalMaxPlusValue.isNonPositive
  plus_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [TropicalMaxPlusValue.maxWeight, max_assoc]
  plus_comm := fun a b => by
    cases a <;> cases b <;> simp [TropicalMaxPlusValue.maxWeight, max_comm]
  zero_plus := fun a => by cases a <;> rfl
  plus_zero := fun a => by cases a <;> rfl
  times_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [TropicalMaxPlusValue.addWeight, add_assoc]
  one_times := fun a => by cases a <;> simp [TropicalMaxPlusValue.addWeight]
  times_one := fun a => by cases a <;> simp [TropicalMaxPlusValue.addWeight]
  zero_times := fun a => by cases a <;> rfl
  times_zero := fun a => by cases a <;> rfl
  times_distributes_left := fun a b c => by
    cases a <;> cases b <;> cases c <;>
      simp [TropicalMaxPlusValue.addWeight, TropicalMaxPlusValue.maxWeight, rat_add_max_left]
  times_distributes_right := fun a b c => by
    cases a <;> cases b <;> cases c <;>
      simp [TropicalMaxPlusValue.addWeight, TropicalMaxPlusValue.maxWeight, rat_add_max_right]
  star_unfolds_left := fun a ha => by
    cases a with
    | negInf => rfl
    | finite x =>
      simp only [TropicalMaxPlusValue.addWeight, TropicalMaxPlusValue.maxWeight, add_zero,
                 TropicalMaxPlusValue.finite.injEq]
      exact (max_eq_left ha).symm
  star_unfolds_right := fun a ha => by
    cases a with
    | negInf => rfl
    | finite x =>
      simp only [TropicalMaxPlusValue.addWeight, TropicalMaxPlusValue.maxWeight, zero_add,
                 TropicalMaxPlusValue.finite.injEq]
      exact (max_eq_left ha).symm

-- ============================================================================
-- 4. Bottleneck Widest-Path Capacity (`go/semiring/bottleneck.go`)
-- ============================================================================

/-- Non-negative link capacity: either unconstrained (`infinite`, multiplicative identity `one`)
    or a finite non-negative rational bandwidth (`finite val nonneg`). -/
inductive BottleneckCapacity where
  | infinite : BottleneckCapacity
  | finite : (val : ℚ) → (nonneg : 0 ≤ val) → BottleneckCapacity

/-- `Bottleneck.Plus`: choose the wider parallel route (`max`). -/
def BottleneckCapacity.maxCap : BottleneckCapacity → BottleneckCapacity → BottleneckCapacity
  | .infinite, _ => .infinite
  | _, .infinite => .infinite
  | .finite x hx, .finite y _ => .finite (max x y) (le_trans hx (le_max_left x y))

/-- `Bottleneck.Times`: bottleneck link along a sequential path (`min`). -/
def BottleneckCapacity.minCap : BottleneckCapacity → BottleneckCapacity → BottleneckCapacity
  | .infinite, b => b
  | a, .infinite => a
  | .finite x hx, .finite y hy => .finite (min x y) (le_min hx hy)

/-- `Bottleneck` widest-path semiring: `(max, min, 0, +∞, _ => +∞)` (always convergent). -/
def bottleneckCapacity : StarSemiring BottleneckCapacity where
  zero := .finite 0 (le_refl 0)
  one := .infinite
  plus := BottleneckCapacity.maxCap
  times := BottleneckCapacity.minCap
  star := fun _ => .infinite
  isConvergent := fun _ => True
  plus_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [BottleneckCapacity.maxCap, max_assoc]
  plus_comm := fun a b => by
    cases a <;> cases b <;> simp [BottleneckCapacity.maxCap, max_comm]
  zero_plus := fun a => by
    cases a with
    | infinite => rfl
    | finite x hx => simp [BottleneckCapacity.maxCap, max_eq_right hx]
  plus_zero := fun a => by
    cases a with
    | infinite => rfl
    | finite x hx => simp [BottleneckCapacity.maxCap, max_eq_left hx]
  times_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [BottleneckCapacity.minCap, min_assoc]
  one_times := fun a => by cases a <;> rfl
  times_one := fun a => by cases a <;> rfl
  zero_times := fun a => by
    cases a with
    | infinite => rfl
    | finite x hx => simp [BottleneckCapacity.minCap, min_eq_left hx]
  times_zero := fun a => by
    cases a with
    | infinite => rfl
    | finite x hx => simp [BottleneckCapacity.minCap, min_eq_right hx]
  times_distributes_left := fun a b c => by
    cases a <;> cases b <;> cases c <;>
      simp [BottleneckCapacity.minCap, BottleneckCapacity.maxCap, min_max_distrib_left]
  times_distributes_right := fun a b c => by
    cases a <;> cases b <;> cases c <;>
      simp [BottleneckCapacity.minCap, BottleneckCapacity.maxCap, min_max_distrib_right]
  star_unfolds_left := fun a _ => by cases a <;> rfl
  star_unfolds_right := fun a _ => by cases a <;> rfl

-- ============================================================================
-- 5. MaxProduct & SumProduct Probabilistic Semirings (`maxproduct.go`, `sumproduct.go`)
-- ============================================================================

/-- Probability in `[0, 1]` for `MaxProduct` Viterbi MAP decoding (`go/semiring/maxproduct.go`). -/
abbrev UnitProb := { q : ℚ // 0 ≤ q ∧ q ≤ 1 }

private theorem rat_mul_max_left {x : ℚ} (hx : 0 ≤ x) (y z : ℚ) :
    x * max y z = max (x * y) (x * z) := by
  by_cases h : y ≤ z
  · rw [max_eq_right h, max_eq_right (mul_le_mul_of_nonneg_left h hx)]
  · have h' : z ≤ y := le_of_not_ge h
    rw [max_eq_left h', max_eq_left (mul_le_mul_of_nonneg_left h' hx)]

private theorem rat_mul_max_right {z : ℚ} (hz : 0 ≤ z) (x y : ℚ) :
    max x y * z = max (x * z) (y * z) := by
  by_cases h : x ≤ y
  · rw [max_eq_right h, max_eq_right (mul_le_mul_of_nonneg_right h hz)]
  · have h' : y ≤ x := le_of_not_ge h
    rw [max_eq_left h', max_eq_left (mul_le_mul_of_nonneg_right h' hz)]

/-- `MaxProduct` semiring over `[0, 1]`: `(max, *, 0, 1, _ => 1)` (always convergent on `[0, 1]`). -/
def maxProduct : StarSemiring UnitProb where
  zero := ⟨0, le_refl 0, by norm_num⟩
  one := ⟨1, by norm_num, le_refl 1⟩
  plus := fun a b => ⟨max a.val b.val, le_trans a.property.1 (le_max_left _ _),
                      max_le a.property.2 b.property.2⟩
  times := fun a b => ⟨a.val * b.val, mul_nonneg a.property.1 b.property.1,
                       (mul_le_of_le_one_left b.property.1 a.property.2).trans b.property.2⟩
  star := fun _ => ⟨1, by norm_num, le_refl 1⟩
  isConvergent := fun _ => True
  plus_assoc := fun a b c => Subtype.ext (max_assoc a.val b.val c.val)
  plus_comm := fun a b => Subtype.ext (max_comm a.val b.val)
  zero_plus := fun a => Subtype.ext (max_eq_right a.property.1)
  plus_zero := fun a => Subtype.ext (max_eq_left a.property.1)
  times_assoc := fun a b c => Subtype.ext (mul_assoc a.val b.val c.val)
  one_times := fun a => Subtype.ext (one_mul a.val)
  times_one := fun a => Subtype.ext (mul_one a.val)
  zero_times := fun a => Subtype.ext (zero_mul a.val)
  times_zero := fun a => Subtype.ext (mul_zero a.val)
  times_distributes_left := fun a b c => Subtype.ext (rat_mul_max_left a.property.1 b.val c.val)
  times_distributes_right := fun a b c => Subtype.ext (rat_mul_max_right c.property.1 a.val b.val)
  star_unfolds_left := fun a _ => Subtype.ext (by simp [max_eq_left a.property.2])
  star_unfolds_right := fun a _ => Subtype.ext (by simp [max_eq_left a.property.2])

/-- Non-negative rational weight `ℚ≥0` for `SumProduct` (`go/semiring/sumproduct.go`). -/
abbrev NonNegRat := { q : ℚ // 0 ≤ q }

/-- `SumProduct` semiring over `ℚ≥0`: `(+, *, 0, 1, a => (1 - a)⁻¹)` guarded by `a < 1`. -/
def sumProduct : StarSemiring NonNegRat where
  zero := ⟨0, le_refl 0⟩
  one := ⟨1, by norm_num⟩
  plus := fun a b => ⟨a.val + b.val, add_nonneg a.property b.property⟩
  times := fun a b => ⟨a.val * b.val, mul_nonneg a.property b.property⟩
  star := fun a =>
    if h : a.val < 1 then
      ⟨(1 - a.val)⁻¹, inv_nonneg.mpr (by linarith)⟩
    else
      ⟨0, le_refl 0⟩
  isConvergent := fun a => a.val < 1
  plus_assoc := fun a b c => Subtype.ext (add_assoc a.val b.val c.val)
  plus_comm := fun a b => Subtype.ext (add_comm a.val b.val)
  zero_plus := fun a => Subtype.ext (zero_add a.val)
  plus_zero := fun a => Subtype.ext (add_zero a.val)
  times_assoc := fun a b c => Subtype.ext (mul_assoc a.val b.val c.val)
  one_times := fun a => Subtype.ext (one_mul a.val)
  times_one := fun a => Subtype.ext (mul_one a.val)
  zero_times := fun a => Subtype.ext (zero_mul a.val)
  times_zero := fun a => Subtype.ext (mul_zero a.val)
  times_distributes_left := fun a b c => Subtype.ext (mul_add a.val b.val c.val)
  times_distributes_right := fun a b c => Subtype.ext (add_mul a.val b.val c.val)
  star_unfolds_left := fun a ha => by
    apply Subtype.ext
    simp only [dite_eq_left ha]
    have hne : (1 : ℚ) - a.val ≠ 0 := by linarith
    field_simp [hne]
    ring
  star_unfolds_right := fun a ha => by
    apply Subtype.ext
    simp only [dite_eq_left ha]
    have hne : (1 : ℚ) - a.val ≠ 0 := by linarith
    field_simp [hne]
    ring

-- ============================================================================
-- 6. Product & Lexicographic Combinators (`product.go`, `lexicographic.go`)
-- ============================================================================

/-- `Product[A, B]` component-wise direct product of two star-semirings. -/
def productSemiring {α β : Type*} (sa : StarSemiring α) (sb : StarSemiring β) :
    StarSemiring (α × β) where
  zero := (sa.zero, sb.zero)
  one := (sa.one, sb.one)
  plus := fun x y => (sa.plus x.1 y.1, sb.plus x.2 y.2)
  times := fun x y => (sa.times x.1 y.1, sb.times x.2 y.2)
  star := fun x => (sa.star x.1, sb.star x.2)
  isConvergent := fun x => sa.isConvergent x.1 ∧ sb.isConvergent x.2
  plus_assoc := fun _ _ _ => Prod.ext (sa.plus_assoc _ _ _) (sb.plus_assoc _ _ _)
  plus_comm := fun _ _ => Prod.ext (sa.plus_comm _ _) (sb.plus_comm _ _)
  zero_plus := fun _ => Prod.ext (sa.zero_plus _) (sb.zero_plus _)
  plus_zero := fun _ => Prod.ext (sa.plus_zero _) (sb.plus_zero _)
  times_assoc := fun _ _ _ => Prod.ext (sa.times_assoc _ _ _) (sb.times_assoc _ _ _)
  one_times := fun _ => Prod.ext (sa.one_times _) (sb.one_times _)
  times_one := fun _ => Prod.ext (sa.times_one _) (sb.times_one _)
  zero_times := fun _ => Prod.ext (sa.zero_times _) (sb.zero_times _)
  times_zero := fun _ => Prod.ext (sa.times_zero _) (sb.times_zero _)
  times_distributes_left := fun _ _ _ =>
    Prod.ext (sa.times_distributes_left _ _ _) (sb.times_distributes_left _ _ _)
  times_distributes_right := fun _ _ _ =>
    Prod.ext (sa.times_distributes_right _ _ _) (sb.times_distributes_right _ _ _)
  star_unfolds_left := fun _ ha =>
    Prod.ext (sa.star_unfolds_left _ ha.1) (sb.star_unfolds_left _ ha.2)
  star_unfolds_right := fun _ ha =>
    Prod.ext (sa.star_unfolds_right _ ha.1) (sb.star_unfolds_right _ ha.2)

/-- Lexicographic choice over `(Bottleneck, TropicalMinPlus)` for the hazard counterexample. -/
def lexBottleneckPlus (x y : ℚ × ℚ) : ℚ × ℚ :=
  if x.1 > y.1 then x
  else if y.1 > x.1 then y
  else (x.1, min x.2 y.2)

/-- Lexicographic chaining over `(Bottleneck, TropicalMinPlus)` for the hazard counterexample. -/
def lexBottleneckTimes (x y : ℚ × ℚ) : ℚ × ℚ :=
  (min x.1 y.1, x.2 + y.2)

/--
Certifies the hazard documented in `go/semiring/README.md` and `go/semiring/lexicographic.go`:
Pairing `Bottleneck` (`max, min`) as the primary component `A` of `Lexicographic[A, B]`
**directly violates left-distributivity** because `min` is not cancellative:
  `a ⊗ (b ⊕ c) = (5, 0) ⊗ (20, 2) = (5, 2)`
  `(a ⊗ b) ⊕ (a ⊗ c) = (5, 1) ⊕ (5, 2) = (5, 1) ≠ (5, 2)`.
-/
theorem bottleneck_lexicographic_fails_left_distrib :
    let a : ℚ × ℚ := (5, 0)
    let b : ℚ × ℚ := (10, 1)
    let c : ℚ × ℚ := (20, 2)
    lexBottleneckTimes a (lexBottleneckPlus b c) ≠
      lexBottleneckPlus (lexBottleneckTimes a b) (lexBottleneckTimes a c) := by
  simp only [lexBottleneckPlus, lexBottleneckTimes]
  norm_num

/-- Finite lexicographic `(primaryCost, secondaryCost)` pair or `+∞` (absent path),
    certifying the positive `Lexicographic[TropicalMinPlus, TropicalMinPlus]` case
    (`go/semiring/lexicographic.go`). -/
inductive LexMinPlusValue where
  | posInf : LexMinPlusValue
  | finite : ℚ → ℚ → LexMinPlusValue
  deriving DecidableEq

/-- Lexicographic minimum: smaller primary cost wins; ties break by smaller secondary cost. -/
def LexMinPlusValue.lexMin : LexMinPlusValue → LexMinPlusValue → LexMinPlusValue
  | .posInf, b => b
  | a, .posInf => a
  | .finite x1 x2, .finite y1 y2 =>
    if x1 < y1 then .finite x1 x2
    else if y1 < x1 then .finite y1 y2
    else .finite x1 (min x2 y2)

/-- Lexicographic sequential composition: add both primary and secondary costs. -/
def LexMinPlusValue.lexAdd : LexMinPlusValue → LexMinPlusValue → LexMinPlusValue
  | .posInf, _ => .posInf
  | _, .posInf => .posInf
  | .finite x1 x2, .finite y1 y2 => .finite (x1 + y1) (x2 + y2)

/-- `Lexicographic[TropicalMinPlus, TropicalMinPlus]` star-semiring (positive soundness
    proof contrasting with `bottleneck_lexicographic_fails_left_distrib`). -/
def lexicographicMinPlus : StarSemiring LexMinPlusValue where
  zero := .posInf
  one := .finite 0 0
  plus := LexMinPlusValue.lexMin
  times := LexMinPlusValue.lexAdd
  star := fun _ => .finite 0 0
  isConvergent := fun a =>
    match a with
    | .posInf => True
    | .finite x1 x2 => 0 < x1 ∨ (x1 = 0 ∧ 0 ≤ x2)
  plus_assoc := fun a b c => by
    cases a with
    | posInf => rfl
    | finite x1 x2 =>
      cases b with
      | posInf => rfl
      | finite y1 y2 =>
        cases c with
        | posInf => simp only [LexMinPlusValue.lexMin]; split_ifs <;> rfl
        | finite z1 z2 =>
          simp only [LexMinPlusValue.lexMin]
          split_ifs <;> dsimp only <;> split_ifs <;>
            first | rfl | (exfalso; linarith) | (congr 1; exact min_assoc _ _ _)
  plus_comm := fun a b => by
    cases a <;> cases b <;> simp only [LexMinPlusValue.lexMin]
    split_ifs <;>
      first | rfl | (exfalso; linarith) | (congr 1 <;> first | linarith | exact min_comm _ _)
  zero_plus := fun a => by cases a <;> rfl
  plus_zero := fun a => by cases a <;> rfl
  times_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [LexMinPlusValue.lexAdd, add_assoc]
  one_times := fun a => by cases a <;> simp [LexMinPlusValue.lexAdd]
  times_one := fun a => by cases a <;> simp [LexMinPlusValue.lexAdd]
  zero_times := fun a => by cases a <;> rfl
  times_zero := fun a => by cases a <;> rfl
  times_distributes_left := fun a b c => by
    cases a with
    | posInf => cases b <;> cases c <;> rfl
    | finite x1 x2 =>
      cases b with
      | posInf => cases c <;> rfl
      | finite y1 y2 =>
        cases c with
        | posInf => rfl
        | finite z1 z2 =>
          simp only [LexMinPlusValue.lexMin, LexMinPlusValue.lexAdd]
          split_ifs <;> dsimp only <;>
            first | (exfalso; linarith) | (congr 1; exact add_min x2 y2 z2)
  times_distributes_right := fun a b c => by
    cases a with
    | posInf => cases b <;> cases c <;> rfl
    | finite x1 x2 =>
      cases b with
      | posInf => cases c <;> rfl
      | finite y1 y2 =>
        cases c with
        | posInf => simp only [LexMinPlusValue.lexMin, LexMinPlusValue.lexAdd]; split_ifs <;> rfl
        | finite z1 z2 =>
          simp only [LexMinPlusValue.lexMin, LexMinPlusValue.lexAdd]
          split_ifs <;> dsimp only <;>
            first | (exfalso; linarith) | (congr 1; exact min_add x2 y2 z2)
  star_unfolds_left := fun a ha => by
    cases a with
    | posInf => rfl
    | finite x1 x2 =>
      simp only [LexMinPlusValue.lexAdd, LexMinPlusValue.lexMin, add_zero]
      rcases ha with h1 | ⟨rfl, h2⟩
      · simp [h1]
      · simp only [lt_irrefl, ↓reduceIte]
        congr 1
        exact (min_eq_left h2).symm
  star_unfolds_right := fun a ha => by
    cases a with
    | posInf => rfl
    | finite x1 x2 =>
      simp only [LexMinPlusValue.lexAdd, LexMinPlusValue.lexMin, zero_add]
      rcases ha with h1 | ⟨rfl, h2⟩
      · simp [h1]
      · simp only [lt_irrefl, ↓reduceIte]
        congr 1
        exact (min_eq_left h2).symm

-- ============================================================================
-- 7. Expectation (First-Order Dual-Number) Semiring (`expectation.go`)
-- ============================================================================

/--
Exact rational first-order expectation pair `(probability, weightedValue) ∈ ℚ≥0 × ℚ` certifying
`go/semiring/expectation.go` (`ExpectationValue`, Eisner 2002 / Li & Eisner 2009).
-/
@[ext]
structure ExpectationRat where
  probability : ℚ
  probability_nonneg : 0 ≤ probability
  weightedValue : ℚ

/--
`Expectation` star-semiring over `ℚ≥0 × ℚ`:
  - `plus (p1, v1) (p2, v2) = (p1 + p2, v1 + v2)`
  - `times (p1, v1) (p2, v2) = (p1 * p2, p1 * v2 + p2 * v1)` (Leibniz product rule)
  - `star (p, v) = ((1 - p)⁻¹, v * ((1 - p)⁻¹) ^ 2)` guarded by `p < 1`.
-/
def expectationSemiring : StarSemiring ExpectationRat where
  zero := ⟨0, le_refl 0, 0⟩
  one := ⟨1, by norm_num, 0⟩
  plus := fun a b =>
    ⟨a.probability + b.probability, add_nonneg a.probability_nonneg b.probability_nonneg,
     a.weightedValue + b.weightedValue⟩
  times := fun a b =>
    ⟨a.probability * b.probability, mul_nonneg a.probability_nonneg b.probability_nonneg,
     a.probability * b.weightedValue + b.probability * a.weightedValue⟩
  star := fun a =>
    if h : a.probability < 1 then
      let inv := (1 - a.probability)⁻¹
      ⟨inv, inv_nonneg.mpr (by linarith), a.weightedValue * inv * inv⟩
    else
      ⟨0, le_refl 0, 0⟩
  isConvergent := fun a => a.probability < 1
  plus_assoc := fun a b c => by ext <;> dsimp only <;> ring
  plus_comm := fun a b => by ext <;> dsimp only <;> ring
  zero_plus := fun a => by ext <;> dsimp only <;> ring
  plus_zero := fun a => by ext <;> dsimp only <;> ring
  times_assoc := fun a b c => by ext <;> dsimp only <;> ring
  one_times := fun a => by ext <;> dsimp only <;> ring
  times_one := fun a => by ext <;> dsimp only <;> ring
  zero_times := fun a => by ext <;> dsimp only <;> ring
  times_zero := fun a => by ext <;> dsimp only <;> ring
  times_distributes_left := fun a b c => by ext <;> dsimp only <;> ring
  times_distributes_right := fun a b c => by ext <;> dsimp only <;> ring
  star_unfolds_left := fun a ha => by
    ext
    · dsimp only
      simp only [dite_eq_left ha]
      have hne : (1 : ℚ) - a.probability ≠ 0 := by linarith
      field_simp [hne]
      ring
    · dsimp only
      simp only [dite_eq_left ha]
      have hne : (1 : ℚ) - a.probability ≠ 0 := by linarith
      field_simp [hne]
      ring
  star_unfolds_right := fun a ha => by
    ext
    · dsimp only
      simp only [dite_eq_left ha]
      have hne : (1 : ℚ) - a.probability ≠ 0 := by linarith
      field_simp [hne]
      ring
    · dsimp only
      simp only [dite_eq_left ha]
      have hne : (1 : ℚ) - a.probability ≠ 0 := by linarith
      field_simp [hne]
      ring

-- ============================================================================
-- 9. Divisibility & DualDivisibility Conway Star-Semirings (`go/semiring/divisibility.go`)
-- ============================================================================

private theorem nat_lcm_gcd_distrib_left (a b c : ℕ) :
    Nat.lcm a (Nat.gcd b c) = Nat.gcd (Nat.lcm a b) (Nat.lcm a c) := by
  by_cases ha : a = 0
  · subst ha; simp
  by_cases hb : b = 0
  · subst hb; simp
  by_cases hc : c = 0
  · subst hc; simp
  have hg : Nat.gcd b c ≠ 0 := by
    intro h; exact hb (Nat.gcd_eq_zero_iff.mp h).1
  apply Nat.eq_of_factorization_eq
  · exact Nat.lcm_ne_zero ha hg
  · intro h
    exact Nat.lcm_ne_zero ha hb (Nat.gcd_eq_zero_iff.mp h).1
  · intro p
    rw [Nat.factorization_lcm ha hg, Nat.factorization_gcd hb hc,
        Nat.factorization_gcd (Nat.lcm_ne_zero ha hb) (Nat.lcm_ne_zero ha hc),
        Nat.factorization_lcm ha hb, Nat.factorization_lcm ha hc]
    simp only [Finsupp.sup_apply, Finsupp.inf_apply]
    exact max_min_distrib_left _ _ _

private theorem nat_gcd_lcm_distrib_left (a b c : ℕ) :
    Nat.gcd a (Nat.lcm b c) = Nat.lcm (Nat.gcd a b) (Nat.gcd a c) := by
  by_cases ha : a = 0
  · subst ha; simp
  by_cases hb : b = 0
  · subst hb; simp only [Nat.lcm_zero_left, Nat.gcd_zero_right]
    exact (Nat.lcm_eq_left (Nat.gcd_dvd_left a c)).symm
  by_cases hc : c = 0
  · subst hc; simp only [Nat.lcm_zero_right, Nat.gcd_zero_right]
    exact (Nat.lcm_eq_right (Nat.gcd_dvd_left a b)).symm
  apply Nat.eq_of_factorization_eq
  · intro h; exact ha (Nat.gcd_eq_zero_iff.mp h).1
  · exact Nat.lcm_ne_zero
      (fun h => ha (Nat.gcd_eq_zero_iff.mp h).1)
      (fun h => ha (Nat.gcd_eq_zero_iff.mp h).1)
  · intro p
    rw [Nat.factorization_gcd ha (Nat.lcm_ne_zero hb hc), Nat.factorization_lcm hb hc,
        Nat.factorization_lcm
          (fun h => ha (Nat.gcd_eq_zero_iff.mp h).1)
          (fun h => ha (Nat.gcd_eq_zero_iff.mp h).1),
        Nat.factorization_gcd ha hb, Nat.factorization_gcd ha hc]
    simp only [Finsupp.sup_apply, Finsupp.inf_apply]
    exact min_max_distrib_left _ _ _

/--
`Divisibility` Conway star-semiring (`go/semiring/divisibility.go`): `(ℕ, gcd, lcm, 0, 1, _ => 1)`.
Unconditionally convergent with order-invariant elimination via `eliminate_one_node_is_order_invariant`.
-/
def divisibilityConway : ConwayStarSemiring ℕ where
  zero := 0
  one := 1
  plus := Nat.gcd
  times := Nat.lcm
  star := fun _ => 1
  isConvergent := fun _ => True
  plus_assoc := Nat.gcd_assoc
  plus_comm := Nat.gcd_comm
  zero_plus := Nat.gcd_zero_left
  plus_zero := Nat.gcd_zero_right
  times_assoc := Nat.lcm_assoc
  one_times := Nat.lcm_one_left
  times_one := Nat.lcm_one_right
  zero_times := Nat.lcm_zero_left
  times_zero := Nat.lcm_zero_right
  times_distributes_left := nat_lcm_gcd_distrib_left
  times_distributes_right := fun a b c => by
    rw [Nat.lcm_comm (Nat.gcd a b) c, nat_lcm_gcd_distrib_left, Nat.lcm_comm c a, Nat.lcm_comm c b]
  star_unfolds_left := fun a _ => by simp
  star_unfolds_right := fun a _ => by simp
  star_sum := fun _ _ => by simp
  star_product := fun _ _ => by simp

/--
`DualDivisibility` Conway star-semiring (`go/semiring/divisibility.go`): `(ℕ, lcm, gcd, 1, 0, _ => 0)`.
Here `0` is the divisibility top element (`∀ n, n ∣ 0`). Unconditionally convergent with
order-invariant elimination via `eliminate_one_node_is_order_invariant`.
-/
def dualDivisibilityConway : ConwayStarSemiring ℕ where
  zero := 1
  one := 0
  plus := Nat.lcm
  times := Nat.gcd
  star := fun _ => 0
  isConvergent := fun _ => True
  plus_assoc := Nat.lcm_assoc
  plus_comm := Nat.lcm_comm
  zero_plus := Nat.lcm_one_left
  plus_zero := Nat.lcm_one_right
  times_assoc := Nat.gcd_assoc
  one_times := Nat.gcd_zero_left
  times_one := Nat.gcd_zero_right
  zero_times := Nat.gcd_one_left
  times_zero := Nat.gcd_one_right
  times_distributes_left := nat_gcd_lcm_distrib_left
  times_distributes_right := fun a b c => by
    rw [Nat.gcd_comm (Nat.lcm a b) c, nat_gcd_lcm_distrib_left, Nat.gcd_comm c a, Nat.gcd_comm c b]
  star_unfolds_left := fun a _ => by simp
  star_unfolds_right := fun a _ => by simp
  star_sum := fun _ _ => by simp
  star_product := fun _ _ => by simp

end DGS

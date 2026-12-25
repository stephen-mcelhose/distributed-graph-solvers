/-
Certifies:
  - `go/semiring/boolean.go` (`Boolean`)
  - `go/semiring/field.go` (`LinearField`, exact rational model `ℚ`)
  - `go/semiring/tropical.go` (`TropicalMinPlus`)
  - `go/semiring/bottleneck.go` (`Bottleneck`)
  - `go/semiring/product.go` (`Product[A, B]`)
  - `go/semiring/lexicographic.go` (hazard proof why `Bottleneck` cannot be component `A`)
-/
import Mathlib.Data.Rat.Defs
import Mathlib.Tactic.Ring
import Mathlib.Tactic.FieldSimp
import Mathlib.Tactic.Linarith
import Mathlib.Order.WithBot
import DGS.StarSemiring

namespace DGS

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

/-- Exact tropical min-plus value: either `+∞` (`inf`, unreachable) or a finite rational cost. -/
inductive TropicalVal where
  | inf : TropicalVal
  | finite : ℚ → TropicalVal
  deriving DecidableEq, Repr

/-- `TropicalMinPlus.Plus`: minimum cost (`inf` is the additive identity). -/
def TropicalVal.minCost : TropicalVal → TropicalVal → TropicalVal
  | .inf, b => b
  | a, .inf => a
  | .finite x, .finite y => .finite (min x y)

/-- `TropicalMinPlus.Times`: sequential cost addition (`inf` absorbs). -/
def TropicalVal.addCost : TropicalVal → TropicalVal → TropicalVal
  | .inf, _ => .inf
  | _, .inf => .inf
  | .finite x, .finite y => .finite (x + y)

/-- Convergence guard for `TropicalMinPlus` (`go/reducer/guards.go:TropicalMinPlusGuard`): `a ≥ 0`. -/
def TropicalVal.isNonNegative : TropicalVal → Prop
  | .inf => True
  | .finite x => 0 ≤ x

/-- `TropicalMinPlus` exact rational model: `(TropicalVal, min, +, +∞, 0, a => 0)` guarded by `a ≥ 0`. -/
def tropicalMinPlus : StarSemiring TropicalVal where
  zero := .inf
  one := .finite 0
  plus := TropicalVal.minCost
  times := TropicalVal.addCost
  star := fun _ => .finite 0
  isConvergent := TropicalVal.isNonNegative
  plus_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [TropicalVal.minCost, min_assoc]
  plus_comm := fun a b => by
    cases a <;> cases b <;> simp [TropicalVal.minCost, min_comm]
  zero_plus := fun a => by cases a <;> rfl
  plus_zero := fun a => by cases a <;> rfl
  times_assoc := fun a b c => by
    cases a <;> cases b <;> cases c <;> simp [TropicalVal.addCost, add_assoc]
  one_times := fun a => by cases a <;> simp [TropicalVal.addCost]
  times_one := fun a => by cases a <;> simp [TropicalVal.addCost]
  zero_times := fun a => by cases a <;> rfl
  times_zero := fun a => by cases a <;> rfl
  times_distributes_left := fun a b c => by
    cases a with
    | inf => rfl
    | finite x =>
      cases b with
      | inf => cases c <;> rfl
      | finite y =>
        cases c with
        | inf => rfl
        | finite z =>
          simp only [TropicalVal.addCost, TropicalVal.minCost, TropicalVal.finite.injEq]
          by_cases h : y ≤ z
          · rw [min_eq_left h, min_eq_left (by linarith : x + y ≤ x + z)]
          · have h' : z ≤ y := le_of_not_ge h
            rw [min_eq_right h', min_eq_right (by linarith : x + z ≤ x + y)]
  times_distributes_right := fun a b c => by
    cases c with
    | inf => cases a <;> cases b <;> rfl
    | finite z =>
      cases a with
      | inf => cases b <;> rfl
      | finite x =>
        cases b with
        | inf => rfl
        | finite y =>
          simp only [TropicalVal.addCost, TropicalVal.minCost, TropicalVal.finite.injEq]
          by_cases h : x ≤ y
          · rw [min_eq_left h, min_eq_left (by linarith : x + z ≤ y + z)]
          · have h' : y ≤ x := le_of_not_ge h
            rw [min_eq_right h', min_eq_right (by linarith : y + z ≤ x + z)]
  star_unfolds_left := fun a ha => by
    cases a with
    | inf => rfl
    | finite x =>
      simp only [TropicalVal.addCost, TropicalVal.minCost, add_zero, TropicalVal.finite.injEq]
      exact (min_eq_left ha).symm
  star_unfolds_right := fun a ha => by
    cases a with
    | inf => rfl
    | finite x =>
      simp only [TropicalVal.addCost, TropicalVal.minCost, zero_add, TropicalVal.finite.injEq]
      exact (min_eq_left ha).symm

/-- Non-negative rational capacities plus `+∞` for the `Bottleneck` widest-path semiring. -/
abbrev BottleneckCapacity := WithTop { q : ℚ // 0 ≤ q }

/-- `Bottleneck` widest-path semiring: `(max, min, 0, +∞, _ => +∞)` (always convergent). -/
def bottleneckCapacity : StarSemiring BottleneckCapacity where
  zero := (⟨0, le_refl 0⟩ : { q : ℚ // 0 ≤ q })
  one := ⊤
  plus := max
  times := min
  star := fun _ => ⊤
  isConvergent := fun _ => True
  plus_assoc := fun a b c => max_assoc a b c
  plus_comm := fun a b => max_comm a b
  zero_plus := fun a => by
    apply max_eq_right
    cases a with
    | none => exact le_top
    | some x => exact WithTop.coe_le_coe.mpr x.property
  plus_zero := fun a => by
    apply max_eq_left
    cases a with
    | none => exact le_top
    | some x => exact WithTop.coe_le_coe.mpr x.property
  times_assoc := fun a b c => min_assoc a b c
  one_times := fun a => min_eq_right le_top
  times_one := fun a => min_eq_left le_top
  zero_times := fun a => by
    apply min_eq_left
    cases a with
    | none => exact le_top
    | some x => exact WithTop.coe_le_coe.mpr x.property
  times_zero := fun a => by
    apply min_eq_right
    cases a with
    | none => exact le_top
    | some x => exact WithTop.coe_le_coe.mpr x.property
  times_distributes_left := fun a b c => min_max_distrib_left a b c
  times_distributes_right := fun a b c => min_max_distrib_right a b c
  star_unfolds_left := fun _ _ => by simp
  star_unfolds_right := fun _ _ => by simp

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

/--
Certifies the hazard documented in `go/semiring/README.md` and `go/semiring/lexicographic.go`:
`Bottleneck.Times` (`min`) is NOT cancellative (`min 5 10 = min 5 20 = 5` with `10 ≠ 20`),
which breaks left-distributivity if `Bottleneck` is used as the primary component `A` of
`Lexicographic[A, B]`.
-/
theorem bottleneck_is_not_cancellative_for_lexicographic :
    ∃ a b c : ℚ, b ≠ c ∧ min a b = min a c := by
  exact ⟨5, 10, 20, by decide, by decide⟩

end DGS

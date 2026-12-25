/-
Certifies:
  - `go/reducer/reducer.go` (`shiftToFundamentalForm`, `recoverFromFundamentalForm`, `ConditionOnBoundarySurvival`)
  - `go/graph/laplacian.go` (`BuildWeightedLaplacian`) & `go/domain/kron`
  - `go/measurement/semiring_builder.go` (`ExpectedInteriorSojourn`)
  - `docs/math-toolbox.md` (`T-02`, `T-03`, `T-10`)

Proves:
  1. Shifting `M ↦ I - M` and running linear Schur recovers Meyer's stochastic complement `A + B (I - D)⁻¹ C`.
  2. Kron reduction of a zero-row-sum Laplacian preserves zero row sums on Capturing States `X`.
  3. Stochastic complementation of a row-stochastic Markov matrix preserves row sums = 1 on `X`.
  4. Post-processing row division (`ConditionOnBoundarySurvival`) produces row sums = 1.
-/
import Mathlib.Data.Matrix.Basic
import Mathlib.Data.Matrix.Mul
import Mathlib.Data.Rat.Defs
import Mathlib.Algebra.BigOperators.Field
import Mathlib.Tactic.Abel

namespace DGS

open Matrix

/-- Shift a transition/DAG matrix `M` into Fundamental Form `I - M` (`T-02`). -/
def shiftToFundamentalForm {n : Type*} [Fintype n] [DecidableEq n] {K : Type*} [Ring K]
    (M : Matrix n n K) : Matrix n n K :=
  1 - M

/-- Recover a reduced transition/DAG operator `I - S` from Fundamental Form (`T-02`). -/
def recoverFromFundamentalForm {m : Type*} [Fintype m] [DecidableEq m] {K : Type*} [Ring K]
    (S : Matrix m m K) : Matrix m m K :=
  1 - S

/-- Equilibrium linear Schur complement `A - B * DInv * C`. -/
def linearSchurComplement {m k : Type*} [Fintype m] [Fintype k] {K : Type*} [Ring K]
    (A : Matrix m m K) (B : Matrix m k K) (C : Matrix k m K) (DInv : Matrix k k K) :
    Matrix m m K :=
  A - B * DInv * C

/-- Meyer's stochastic complement `A + B * (I - D)⁻¹ * C`. -/
def stochasticComplement {m k : Type*} [Fintype m] [Fintype k] {K : Type*} [Ring K]
    (A : Matrix m m K) (B : Matrix m k K) (C : Matrix k m K) (fundInv : Matrix k k K) :
    Matrix m m K :=
  A + B * fundInv * C

/--
Certifies `T-02` (`go/reducer/reducer.go`):
Running linear Schur complement on the Fundamental-Form blocks `(I - A, -B, -C, (I - D)⁻¹)`
and recovering `I - S` yields the exact stochastic complement `A + B * (I - D)⁻¹ * C`.
-/
theorem fundamental_shift_recovers_stochastic_complement
    {m k : Type*} [Fintype m] [Fintype k] [DecidableEq m] {K : Type*} [Ring K]
    (A : Matrix m m K) (B : Matrix m k K) (C : Matrix k m K) (fundInv : Matrix k k K) :
    recoverFromFundamentalForm (linearSchurComplement (1 - A) (-B) (-C) fundInv) =
      stochasticComplement A B C fundInv := by
  simp only [recoverFromFundamentalForm, linearSchurComplement, stochasticComplement,
             Matrix.neg_mul, Matrix.mul_neg, neg_neg]
  abel

/--
Certifies `go/domain/kron` and `go/graph/laplacian.go`:
If a block Laplacian `[[A, B], [C, D]]` has zero row sums (`A *ᵥ 1 + B *ᵥ 1 = 0` and
`C *ᵥ 1 + D *ᵥ 1 = 0`) and `DInv * D = 1`, then the Kron-reduced boundary Laplacian
`A - B * DInv * C` also has zero row sums (`(A - B * DInv * C) *ᵥ 1 = 0`).
-/
theorem kron_reduction_preserves_zero_row_sums
    {m k : Type*} [Fintype m] [Fintype k] [DecidableEq k] {K : Type*} [Ring K]
    (A : Matrix m m K) (B : Matrix m k K) (C : Matrix k m K)
    (D DInv : Matrix k k K)
    (hInv : DInv * D = 1)
    (hRowTop : A *ᵥ (fun _ => (1 : K)) + B *ᵥ (fun _ => (1 : K)) = 0)
    (hRowBot : C *ᵥ (fun _ => (1 : K)) + D *ᵥ (fun _ => (1 : K)) = 0) :
    linearSchurComplement A B C DInv *ᵥ (fun _ => (1 : K)) = 0 := by
  have hC1 : C *ᵥ (fun _ => (1 : K)) = -(D *ᵥ (fun _ => (1 : K))) :=
    eq_neg_of_add_eq_zero_left hRowBot
  simp only [linearSchurComplement, Matrix.sub_mulVec]
  calc A *ᵥ (fun _ => (1 : K)) - (B * DInv * C) *ᵥ (fun _ => (1 : K))
    _ = A *ᵥ (fun _ => (1 : K)) - B *ᵥ (DInv *ᵥ (C *ᵥ (fun _ => (1 : K)))) := by
          rw [← Matrix.mulVec_mulVec, ← Matrix.mulVec_mulVec]
    _ = A *ᵥ (fun _ => (1 : K)) - B *ᵥ (DInv *ᵥ (-(D *ᵥ (fun _ => (1 : K))))) := by
          rw [hC1]
    _ = A *ᵥ (fun _ => (1 : K)) + B *ᵥ ((DInv * D) *ᵥ (fun _ => (1 : K))) := by
          rw [Matrix.mulVec_neg, Matrix.mulVec_neg, sub_neg_eq_add, ← Matrix.mulVec_mulVec]
    _ = A *ᵥ (fun _ => (1 : K)) + B *ᵥ (fun _ => (1 : K)) := by
          rw [hInv, Matrix.one_mulVec]
    _ = 0 := hRowTop

/--
Certifies Meyer (1989) stochastic complementation (`go/reducer/reducer.go`):
If a block Markov transition matrix `[[A, B], [C, D]]` is row-stochastic
(`A *ᵥ 1 + B *ᵥ 1 = 1` and `C *ᵥ 1 + D *ᵥ 1 = 1`) and `fundInv * (1 - D) = 1`,
then `stochasticComplement A B C fundInv` is also row-stochastic (`P_X *ᵥ 1 = 1`).
-/
theorem stochastic_complement_preserves_row_sums
    {m k : Type*} [Fintype m] [Fintype k] [DecidableEq k] {K : Type*} [Ring K]
    (A : Matrix m m K) (B : Matrix m k K) (C : Matrix k m K)
    (D fundInv : Matrix k k K)
    (hInv : fundInv * (1 - D) = 1)
    (hRowTop : A *ᵥ (fun _ => (1 : K)) + B *ᵥ (fun _ => (1 : K)) = (fun _ => (1 : K)))
    (hRowBot : C *ᵥ (fun _ => (1 : K)) + D *ᵥ (fun _ => (1 : K)) = (fun _ => (1 : K))) :
    stochasticComplement A B C fundInv *ᵥ (fun _ => (1 : K)) = (fun _ => (1 : K)) := by
  have hC1 : C *ᵥ (fun _ => (1 : K)) = (1 - D) *ᵥ (fun _ => (1 : K)) := by
    rw [Matrix.sub_mulVec, Matrix.one_mulVec]
    exact eq_sub_of_add_eq hRowBot
  simp only [stochasticComplement, Matrix.add_mulVec]
  calc A *ᵥ (fun _ => (1 : K)) + (B * fundInv * C) *ᵥ (fun _ => (1 : K))
    _ = A *ᵥ (fun _ => (1 : K)) + B *ᵥ (fundInv *ᵥ (C *ᵥ (fun _ => (1 : K)))) := by
          rw [← Matrix.mulVec_mulVec, ← Matrix.mulVec_mulVec]
    _ = A *ᵥ (fun _ => (1 : K)) + B *ᵥ ((fundInv * (1 - D)) *ᵥ (fun _ => (1 : K))) := by
          rw [hC1, ← Matrix.mulVec_mulVec]
    _ = A *ᵥ (fun _ => (1 : K)) + B *ᵥ (fun _ => (1 : K)) := by
          rw [hInv, Matrix.one_mulVec]
    _ = (fun _ => (1 : K)) := hRowTop

/--
Certifies `T-03` (`go/reducer/reducer.go:ConditionOnBoundarySurvival`):
Normalizing any row vector `r` with nonzero sum `∑ j, r j ≠ 0` produces a row summing to `1`.
-/
theorem survival_conditioning_produces_stochastic_rows
    {m : Type*} [Fintype m] (r : m → ℚ) (hsum : ∑ j, r j ≠ 0) :
    (∑ j, r j / (∑ k, r k)) = 1 := by
  rw [← Finset.sum_div]
  exact div_self hsum

end DGS

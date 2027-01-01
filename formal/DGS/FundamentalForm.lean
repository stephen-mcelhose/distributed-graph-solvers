/-
Certifies:
  - `go/reducer/leaves.go` (`shiftToFundamentalForm` L138, `recoverFromFundamentalForm` L150)
  - `go/reducer/reducer.go` (`ConditionOnBoundarySurvival`, scale-invariant conditioning)
  - `go/graph/laplacian.go` (`BuildWeightedLaplacian`) & `go/domain/kron`
  - `go/domain/factor` (Gaussian precision-matrix marginalization via Schur complement)
  - `go/measurement/semiring_builder.go` (`ExpectedInteriorDwellTime`)
  - `docs/math-toolbox.md` (`T-01`, `T-02`, `T-03`, `T-07`, `T-10`)

Proves:
  1. `frobenius_condition_number_is_scale_invariant` (`T-01`): `κ_F(α·D)² = κ_F(D)²` for `α ≠ 0`.
  2. `fundamental_shift_recovers_stochastic_complement` (`T-02`): shifting `M ↦ I - M`,
     running linear Schur, and recovering `I - S` yields Meyer's `A + B (I - D)⁻¹ C`.
  3. `dag_nilpotent_fundamental_inverse` (`T-02`): for any nilpotent DAG matrix `D^d = 0`,
     `(I - D)⁻¹ = ∑_{j < d} D^j` holds exactly.
  4. `kron_reduction_preserves_zero_row_sums`: Kron reduction preserves zero row sums.
  5. `stochastic_complement_is_stochastic` (`T-02`): Meyer's stochastic complement preserves
     row sums = 1 and entrywise non-negativity.
  6. `survival_conditioning_is_stochastic` (`T-03`): row normalization produces valid
     probabilities in `[0, 1]` summing to `1`.
  7. `gaussian_block_inverse_matches_schur_complement` (`T-07`): Schur complement of a block
     precision matrix `Λ` is the exact inverse of the marginal covariance block `Σ₁₁`.
  8. `expected_sojourn_is_unique_and_nonnegative` (`T-10`): `(I - P_YY) t = s ↔ t = N s`
     and `t ≥ 0` when `N = (I - P_YY)⁻¹ ≥ 0` and `s ≥ 0`.
-/
import Mathlib.Data.Matrix.Basic
import Mathlib.Data.Matrix.Block
import Mathlib.Data.Matrix.Mul
import Mathlib.Data.Rat.Defs
import Mathlib.Algebra.BigOperators.Field
import Mathlib.Tactic.Abel
import Mathlib.Tactic.FieldSimp
import Mathlib.Tactic.Ring

namespace DGS

open Matrix

/-- The all-ones vector `(1, ..., 1)` over index type `m` and ring `K`. -/
def onesVec (m : Type*) (K : Type*) [One K] : m → K := fun _ => 1

/-- Shift a transition/DAG matrix `M` into Fundamental Form `I - M` (`T-02`, `leaves.go:138`). -/
def shiftToFundamentalForm {n : Type*} [Fintype n] [DecidableEq n] {K : Type*} [Ring K]
    (M : Matrix n n K) : Matrix n n K :=
  1 - M

/-- Recover a reduced transition/DAG operator `I - S` from Fundamental Form (`T-02`, `leaves.go:150`). -/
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

/-- Squared Frobenius norm `‖M‖_F² = ∑_{i, j} M[i, j]²` over exact rationals `ℚ`. -/
def frobeniusNormSq {k : Type*} [Fintype k] (M : Matrix k k ℚ) : ℚ :=
  ∑ i, ∑ j, (M i j) ^ 2

/-- Squared Frobenius condition number `κ_F(D)² = ‖D‖_F² · ‖D⁻¹‖_F²` (`T-01`). -/
def frobeniusConditionSq {k : Type*} [Fintype k] (D DInv : Matrix k k ℚ) : ℚ :=
  frobeniusNormSq D * frobeniusNormSq DInv

/--
Certifies `T-01` (algebraic scale-invariance of Frobenius conditioning in `go/reducer/`):
Scaling a pivot block `D` by any non-zero factor `α ≠ 0` (and its inverse by `α⁻¹`) leaves
the squared Frobenius condition number `κ_F(α·D)² = κ_F(D)²` completely unchanged.
Classical math: **Scale Invariance of the Frobenius Condition Number (`κ_F`)**.
-/
theorem frobenius_condition_number_is_scale_invariant
    {k : Type*} [Fintype k] (D DInv : Matrix k k ℚ) {α : ℚ} (hα : α ≠ 0) :
    frobeniusConditionSq (α • D) (α⁻¹ • DInv) = frobeniusConditionSq D DInv := by
  have hScale : ∀ (c : ℚ) (M : Matrix k k ℚ),
      frobeniusNormSq (c • M) = c ^ 2 * frobeniusNormSq M := by
    intro c M
    simp only [frobeniusNormSq, Matrix.smul_apply, smul_eq_mul, mul_pow, ← Finset.mul_sum]
  simp only [frobeniusConditionSq, hScale]
  field_simp [hα]

/--
Certifies `T-02` (`go/reducer/leaves.go:138, 150`):
Running linear Schur complement on the Fundamental-Form blocks `(I - A, -B, -C, (I - D)⁻¹)`
and recovering `I - S` yields the exact stochastic complement `A + B * (I - D)⁻¹ * C`.
Classical math: **Meyer's Stochastic Complementation via Fundamental Form (`I - M`)** (Meyer 1989).
-/
theorem fundamental_shift_recovers_stochastic_complement
    {m k : Type*} [Fintype m] [Fintype k] [DecidableEq m] {K : Type*} [Ring K]
    (A : Matrix m m K) (B : Matrix m k K) (C : Matrix k m K) (fundInv : Matrix k k K) :
    recoverFromFundamentalForm
        (linearSchurComplement (shiftToFundamentalForm A) (-B) (-C) fundInv) =
      stochasticComplement A B C fundInv := by
  simp only [shiftToFundamentalForm, recoverFromFundamentalForm, linearSchurComplement,
             stochasticComplement, Matrix.neg_mul, Matrix.mul_neg, neg_neg]
  abel

/--
Certifies `T-02` (DAG nilpotent closure):
For any acyclic internal block `D` with `D ^ d = 0`, the finite Neumann series
`∑ j ∈ range d, D^j` is the exact two-sided inverse of `shiftToFundamentalForm D = I - D`.
Classical math: **Finite Neumann Series for Nilpotent Operators**.
-/
theorem dag_nilpotent_fundamental_inverse
    {k : Type*} [Fintype k] [DecidableEq k] {K : Type*} [Ring K]
    (D : Matrix k k K) (d : ℕ) (hNil : D ^ d = 0) :
    shiftToFundamentalForm D * (∑ j ∈ Finset.range d, D ^ j) = 1 ∧
      (∑ j ∈ Finset.range d, D ^ j) * shiftToFundamentalForm D = 1 := by
  have hGeom : ∀ n : ℕ, (1 - D) * (∑ j ∈ Finset.range n, D ^ j) = 1 - D ^ n := by
    intro n
    induction n with
    | zero => simp
    | succ n ih =>
      rw [Finset.sum_range_succ, mul_add, ih, sub_mul, one_mul, pow_succ']
      abel
  have hGeomR : ∀ n : ℕ, (∑ j ∈ Finset.range n, D ^ j) * (1 - D) = 1 - D ^ n := by
    intro n
    induction n with
    | zero => simp
    | succ n ih =>
      rw [Finset.sum_range_succ, add_mul, ih, mul_sub, mul_one, pow_succ]
      abel
  simp only [shiftToFundamentalForm, hGeom d, hGeomR d, hNil, sub_zero, and_self]

/--
Certifies `go/domain/kron` and `go/graph/laplacian.go`:
If a block Laplacian `[[A, B], [C, D]]` has zero row sums (`A *ᵥ 1 + B *ᵥ 1 = 0` and
`C *ᵥ 1 + D *ᵥ 1 = 0`) and `DInv * D = 1`, then the Kron-reduced boundary Laplacian
`A - B * DInv * C` also has zero row sums (`(A - B * DInv * C) *ᵥ 1 = 0`).
Classical math: **Kron Reduction / Graph Laplacian Zero-Row-Sum Conservation** (Kron 1939; Dörfler & Bullo 2013).
-/
theorem kron_reduction_preserves_zero_row_sums
    {m k : Type*} [Fintype m] [Fintype k] [DecidableEq k] {K : Type*} [Ring K]
    (A : Matrix m m K) (B : Matrix m k K) (C : Matrix k m K)
    (D DInv : Matrix k k K)
    (hInv : DInv * D = 1)
    (hRowTop : A *ᵥ onesVec m K + B *ᵥ onesVec k K = 0)
    (hRowBot : C *ᵥ onesVec m K + D *ᵥ onesVec k K = 0) :
    linearSchurComplement A B C DInv *ᵥ onesVec m K = 0 := by
  have hC1 : C *ᵥ onesVec m K = -(D *ᵥ onesVec k K) :=
    eq_neg_of_add_eq_zero_left hRowBot
  simp only [linearSchurComplement, Matrix.sub_mulVec]
  calc A *ᵥ onesVec m K - (B * DInv * C) *ᵥ onesVec m K
    _ = A *ᵥ onesVec m K - B *ᵥ (DInv *ᵥ (C *ᵥ onesVec m K)) := by
          rw [← Matrix.mulVec_mulVec, ← Matrix.mulVec_mulVec]
    _ = A *ᵥ onesVec m K - B *ᵥ (DInv *ᵥ (-(D *ᵥ onesVec k K))) := by
          rw [hC1]
    _ = A *ᵥ onesVec m K + B *ᵥ ((DInv * D) *ᵥ onesVec k K) := by
          rw [Matrix.mulVec_neg, Matrix.mulVec_neg, sub_neg_eq_add, ← Matrix.mulVec_mulVec]
    _ = A *ᵥ onesVec m K + B *ᵥ onesVec k K := by
          rw [hInv, Matrix.one_mulVec]
    _ = 0 := hRowTop

/--
Certifies Meyer (1989) stochastic complementation (`go/reducer/leaves.go`, `T-02`):
If a block Markov transition matrix `[[A, B], [C, D]]` is row-stochastic and entrywise
non-negative, and `fundInv` is a non-negative left inverse of `shiftToFundamentalForm D = I - D`,
then `stochasticComplement A B C fundInv` is both row-stochastic (`P_X *ᵥ 1 = 1`) and
entrywise non-negative (`∀ i j, 0 ≤ P_X i j`).
Classical math: **Meyer's Stochastic Complement Theorem** (Meyer 1989).
-/
theorem stochastic_complement_is_stochastic
    {m k : Type*} [Fintype m] [Fintype k] [DecidableEq k]
    (A : Matrix m m ℚ) (B : Matrix m k ℚ) (C : Matrix k m ℚ)
    (D fundInv : Matrix k k ℚ)
    (hInv : fundInv * shiftToFundamentalForm D = 1)
    (hRowTop : A *ᵥ onesVec m ℚ + B *ᵥ onesVec k ℚ = onesVec m ℚ)
    (hRowBot : C *ᵥ onesVec m ℚ + D *ᵥ onesVec k ℚ = onesVec k ℚ)
    (hA : ∀ i j, 0 ≤ A i j)
    (hB : ∀ i r, 0 ≤ B i r)
    (hC : ∀ r j, 0 ≤ C r j)
    (hN : ∀ r s, 0 ≤ fundInv r s) :
    stochasticComplement A B C fundInv *ᵥ onesVec m ℚ = onesVec m ℚ ∧
      ∀ i j, 0 ≤ stochasticComplement A B C fundInv i j := by
  constructor
  · have hC1 : C *ᵥ onesVec m ℚ = shiftToFundamentalForm D *ᵥ onesVec k ℚ := by
      simp only [shiftToFundamentalForm, Matrix.sub_mulVec, Matrix.one_mulVec]
      exact eq_sub_of_add_eq hRowBot
    simp only [stochasticComplement, Matrix.add_mulVec]
    calc A *ᵥ onesVec m ℚ + (B * fundInv * C) *ᵥ onesVec m ℚ
      _ = A *ᵥ onesVec m ℚ + B *ᵥ (fundInv *ᵥ (C *ᵥ onesVec m ℚ)) := by
            rw [← Matrix.mulVec_mulVec, ← Matrix.mulVec_mulVec]
      _ = A *ᵥ onesVec m ℚ + B *ᵥ ((fundInv * shiftToFundamentalForm D) *ᵥ onesVec k ℚ) := by
            rw [hC1, ← Matrix.mulVec_mulVec]
      _ = A *ᵥ onesVec m ℚ + B *ᵥ onesVec k ℚ := by
            rw [hInv, Matrix.one_mulVec]
      _ = onesVec m ℚ := hRowTop
  · intro i j
    simp only [stochasticComplement, Matrix.add_apply, Matrix.mul_apply]
    apply add_nonneg (hA i j)
    apply Finset.sum_nonneg
    intro r _
    apply mul_nonneg
    · apply Finset.sum_nonneg
      intro s _
      exact mul_nonneg (hB i s) (hN s r)
    · exact hC r j

/--
Certifies `T-03` (`go/reducer/reducer.go:ConditionOnBoundarySurvival`):
Normalizing any non-negative row vector `r` with strictly positive sum `0 < ∑ j, r j`
produces a valid probability distribution: entries lie in `[0, 1]` and sum to `1`.
Classical math: **Conditional Transition Normalization (Bayes / Survival Conditioning)**.
-/
theorem survival_conditioning_is_stochastic
    {m : Type*} [Fintype m] (r : m → ℚ)
    (hNonneg : ∀ j, 0 ≤ r j)
    (hPos : 0 < ∑ j, r j) :
    (∑ j, r j / (∑ k, r k)) = 1 ∧
      ∀ j, 0 ≤ r j / (∑ k, r k) ∧ r j / (∑ k, r k) ≤ 1 := by
  refine ⟨?_, ?_⟩
  · rw [← Finset.sum_div]
    exact div_self (ne_of_gt hPos)
  · intro j
    refine ⟨div_nonneg (hNonneg j) (le_of_lt hPos), ?_⟩
    rw [div_le_iff₀ hPos, one_mul]
    exact Finset.single_le_sum (fun k _ => hNonneg k) (Finset.mem_univ j)

/--
Certifies `T-07` (algebraic block-inverse identity for Gaussian marginalization in
`go/domain/factor`):
If a block precision matrix `Prec = [[Prec11, Prec12], [Prec21, Prec22]]` and block covariance
matrix `Cov = [[Cov11, Cov12], [Cov21, Cov22]]` satisfy `Prec * Cov = I`, and
`Prec22Inv * Prec22 = I`, then the Schur complement `Prec11 - Prec12 Prec22⁻¹ Prec21` is the
exact left inverse of the marginal covariance block `Cov11`:
  `(Prec11 - Prec12 Prec22⁻¹ Prec21) * Cov11 = I`.
Classical math: **Banachiewicz–Schur Block Matrix Inversion Formula / Gaussian Marginal Precision**.
-/
theorem gaussian_block_inverse_matches_schur_complement
    {m k : Type*} [Fintype m] [Fintype k] [DecidableEq m] [DecidableEq k] {K : Type*} [Ring K]
    (Prec11 : Matrix m m K) (Prec12 : Matrix m k K) (Prec21 : Matrix k m K)
    (Prec22 Prec22Inv : Matrix k k K)
    (Cov11 : Matrix m m K) (Cov12 : Matrix m k K) (Cov21 : Matrix k m K) (Cov22 : Matrix k k K)
    (hBlockInv : Matrix.fromBlocks Prec11 Prec12 Prec21 Prec22 *
                   Matrix.fromBlocks Cov11 Cov12 Cov21 Cov22 = 1)
    (hInv22 : Prec22Inv * Prec22 = 1) :
    linearSchurComplement Prec11 Prec12 Prec21 Prec22Inv * Cov11 = 1 := by
  have hMul :
      Matrix.fromBlocks (Prec11 * Cov11 + Prec12 * Cov21) (Prec11 * Cov12 + Prec12 * Cov22)
                        (Prec21 * Cov11 + Prec22 * Cov21) (Prec21 * Cov12 + Prec22 * Cov22) =
      Matrix.fromBlocks (1 : Matrix m m K) 0 0 (1 : Matrix k k K) := by
    simpa only [Matrix.fromBlocks_multiply, Matrix.fromBlocks_one] using hBlockInv
  have hTopLeft : Prec11 * Cov11 + Prec12 * Cov21 = 1 := by
    have := congrArg Matrix.toBlocks₁₁ hMul
    simpa only [Matrix.toBlocks_fromBlocks₁₁] using this
  have hBotLeft : Prec21 * Cov11 + Prec22 * Cov21 = 0 := by
    have := congrArg Matrix.toBlocks₂₁ hMul
    simpa only [Matrix.toBlocks_fromBlocks₂₁] using this
  have hCov21 : Cov21 = -(Prec22Inv * Prec21 * Cov11) := by
    have hEq : Prec22 * Cov21 = -(Prec21 * Cov11) := eq_neg_of_add_eq_zero_right hBotLeft
    calc Cov21 = 1 * Cov21 := (Matrix.one_mul _).symm
      _ = (Prec22Inv * Prec22) * Cov21 := by rw [hInv22]
      _ = Prec22Inv * (Prec22 * Cov21) := Matrix.mul_assoc _ _ _
      _ = Prec22Inv * (-(Prec21 * Cov11)) := by rw [hEq]
      _ = -(Prec22Inv * Prec21 * Cov11) := by rw [Matrix.mul_neg, Matrix.mul_assoc]
  simp only [linearSchurComplement, Matrix.sub_mul]
  calc Prec11 * Cov11 - Prec12 * Prec22Inv * Prec21 * Cov11
    _ = Prec11 * Cov11 + Prec12 * (-(Prec22Inv * Prec21 * Cov11)) := by
          simp only [Matrix.mul_neg, Matrix.mul_assoc, sub_eq_add_neg]
    _ = Prec11 * Cov11 + Prec12 * Cov21 := by rw [← hCov21]
    _ = 1 := hTopLeft

/--
Certifies `T-10` (`go/measurement/semiring_builder.go:ExpectedInteriorDwellTime`):
Let `P_YY` be the transient interior transition submatrix and `N = (I - P_YY)⁻¹` its
exact non-negative fundamental matrix (`(I - P_YY) * N = I` and `N * (I - P_YY) = I`).
For any non-negative per-node dwell-time vector `s ≥ 0`:
  1. The sojourn balance equation `(I - P_YY) *ᵥ t = s` has the unique solution `t = N *ᵥ s`.
  2. Every component of the expected interior sojourn vector `N *ᵥ s` is non-negative.
Classical math: **Kemeny–Snell Absorbing Markov Fundamental Matrix (`N = (I - P_YY)⁻¹`) Expected Absorption / Sojourn Time**.
-/
theorem expected_sojourn_is_unique_and_nonnegative
    {k : Type*} [Fintype k] [DecidableEq k]
    (P_YY N : Matrix k k ℚ) (s : k → ℚ)
    (hRightInv : shiftToFundamentalForm P_YY * N = 1)
    (hLeftInv : N * shiftToFundamentalForm P_YY = 1)
    (hN : ∀ i j, 0 ≤ N i j)
    (hs : ∀ i, 0 ≤ s i) :
    (∀ t : k → ℚ, shiftToFundamentalForm P_YY *ᵥ t = s ↔ t = N *ᵥ s) ∧
      ∀ i, 0 ≤ (N *ᵥ s) i := by
  constructor
  · intro t
    constructor
    · intro hEq
      calc t = (1 : Matrix k k ℚ) *ᵥ t := (Matrix.one_mulVec t).symm
        _ = (N * shiftToFundamentalForm P_YY) *ᵥ t := by rw [hLeftInv]
        _ = N *ᵥ (shiftToFundamentalForm P_YY *ᵥ t) := (Matrix.mulVec_mulVec _ _ _).symm
        _ = N *ᵥ s := by rw [hEq]
    · intro hEq
      rw [hEq, Matrix.mulVec_mulVec, hRightInv, Matrix.one_mulVec]
  · intro i
    simp only [Matrix.mulVec, dotProduct]
    exact Finset.sum_nonneg fun j _ => mul_nonneg (hN i j) (hs j)

end DGS

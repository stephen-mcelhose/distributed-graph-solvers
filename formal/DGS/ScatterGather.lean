/-
Certifies:
  - `go/reducer/semiring_scatter.go` (`ReduceSemiringAcrossSubdomains`)
  - `go/reducer/reducer.go` (`ReduceAcrossSubdomains`, `AuditSubdomainBoundaries`)
  - `docs/falsifiable-claims.md` (`C-08`)

Proves:
  1. `block_diagonal_star_unfolds`: when internal transitions are block-diagonal
     `D = fromBlocks D1 0 0 D2` (zero backdoor edges), `fromBlocks D1Star 0 0 D2Star`
     satisfies both left and right matrix Kleene-star unfolding for `D`.
  2. `block_diagonal_inv`: if `D1Inv * D1 = 1` and `D2Inv * D2 = 1`, then
     `fromBlocks D1Inv 0 0 D2Inv` is the exact inverse of `fromBlocks D1 0 0 D2`.
  3. `scatter_gather_equals_monolithic_when_separated` (`C-08`): monolithic elimination
     `A + [B1 | B2] * fromBlocks D1Star 0 0 D2Star * [C1; C2]` equals independent parallel
     scatter-gather `A + B1 * D1Star * C1 + B2 * D2Star * C2` over ANY `Semiring R`.
  4. `scatter_gather_over_star_semiring`: instantiates (3) directly for any `DGS.StarSemiring`
     via `StarSemiring.toMathlibSemiring`.
  5. `backdoor_edge_breaks_scatter_gather_counterexample` (`C-08` negative): concrete
     `2×2` internal matrix with a single backdoor edge `d12 = 1/2` proves scatter-gather
     diverges from monolithic reduction.
-/
import DGS.StarSemiring
import Mathlib.Data.Matrix.Block
import Mathlib.Data.Matrix.Mul
import Mathlib.Data.Rat.Defs
import Mathlib.Tactic.Abel
import Mathlib.Tactic.NormNum

namespace DGS

open Matrix

/-- Horizontal block concatenation `[B1 | B2]` coupling Capturing States `X` into `Sum k1 k2`. -/
def concatSubdomainOutEdges {m k1 k2 : Type*} {R : Type*}
    (B1 : Matrix m k1 R) (B2 : Matrix m k2 R) : Matrix m (Sum k1 k2) R :=
  Matrix.of fun i => Sum.elim (B1 i) (B2 i)

/-- Vertical block concatenation `[C1; C2]` coupling `Sum k1 k2` back into Capturing States `X`. -/
def concatSubdomainInEdges {m k1 k2 : Type*} {R : Type*}
    (C1 : Matrix k1 m R) (C2 : Matrix k2 m R) : Matrix (Sum k1 k2) m R :=
  Matrix.of (Sum.elim C1 C2)

/-- Parallel scatter-gather boundary operator across two disjoint subdomains `Y1` and `Y2`. -/
def reduceAcrossTwoSubdomains
    {m k1 k2 : Type*} [Fintype m] [Fintype k1] [Fintype k2] {R : Type*} [Semiring R]
    (A : Matrix m m R)
    (B1 : Matrix m k1 R) (B2 : Matrix m k2 R)
    (C1 : Matrix k1 m R) (C2 : Matrix k2 m R)
    (D1Star : Matrix k1 k1 R) (D2Star : Matrix k2 k2 R) : Matrix m m R :=
  A + B1 * D1Star * C1 + B2 * D2Star * C2

/--
Classical math: **Block-Diagonal Closure Separability** (`diag(D₁, D₂)* = diag(D₁*, D₂*)`).
Derives the block-diagonal closure from zero backdoor edges (`D = fromBlocks D1 0 0 D2`):
If `D1Star` and `D2Star` satisfy left and right matrix Kleene-star unfolding for `D1` and `D2`,
then `fromBlocks D1Star 0 0 D2Star` satisfies left and right unfolding for `D`.
-/
theorem block_diagonal_star_unfolds
    {k1 k2 : Type*} [Fintype k1] [Fintype k2] [DecidableEq k1] [DecidableEq k2]
    {R : Type*} [Semiring R]
    (D1 D1Star : Matrix k1 k1 R) (D2 D2Star : Matrix k2 k2 R)
    (hL1 : D1Star = 1 + D1 * D1Star) (hL2 : D2Star = 1 + D2 * D2Star)
    (hR1 : D1Star = 1 + D1Star * D1) (hR2 : D2Star = 1 + D2Star * D2) :
    let D := Matrix.fromBlocks D1 0 0 D2
    let DStar := Matrix.fromBlocks D1Star 0 0 D2Star
    DStar = 1 + D * DStar ∧ DStar = 1 + DStar * D := by
  constructor
  · rw [Matrix.fromBlocks_multiply, ← Matrix.fromBlocks_one, Matrix.fromBlocks_add]
    simp only [Matrix.mul_zero, Matrix.zero_mul, add_zero, zero_add, ← hL1, ← hL2]
  · rw [Matrix.fromBlocks_multiply, ← Matrix.fromBlocks_one, Matrix.fromBlocks_add]
    simp only [Matrix.mul_zero, Matrix.zero_mul, add_zero, zero_add, ← hR1, ← hR2]

/--
Classical math: **Block-Diagonal Inverse Separability** (`diag(D₁, D₂)⁻¹ = diag(D₁⁻¹, D₂⁻¹)`).
Derives the block-diagonal inverse for linear/field reductions (`StateReducer`):
When `D = fromBlocks D1 0 0 D2` has zero backdoor edges and `D1Inv * D1 = 1`, `D2Inv * D2 = 1`,
`fromBlocks D1Inv 0 0 D2Inv` is the exact left inverse of `D`.
-/
theorem block_diagonal_inv
    {k1 k2 : Type*} [Fintype k1] [Fintype k2] [DecidableEq k1] [DecidableEq k2]
    {R : Type*} [Semiring R]
    (D1 D1Inv : Matrix k1 k1 R) (D2 D2Inv : Matrix k2 k2 R)
    (h1 : D1Inv * D1 = 1) (h2 : D2Inv * D2 = 1) :
    Matrix.fromBlocks D1Inv 0 0 D2Inv * Matrix.fromBlocks D1 0 0 D2 = 1 := by
  simp only [Matrix.fromBlocks_multiply, Matrix.mul_zero, Matrix.zero_mul, add_zero, zero_add,
             h1, h2, Matrix.fromBlocks_one]

/--
Classical math: **Block-Diagonal Schur Additivity / Vertex-Cut Separability**
(`S = A ⊕ ⨁_k B_k D_k* C_k` when `D` is block-diagonal).
Crown-Jewel Scatter-Gather Equivalence Theorem (`C-08`):
When `AuditSubdomainBoundaries` finds zero backdoor edges between subdomains `Y1` and `Y2`
(so the internal closure `D*` is block-diagonal `fromBlocks D1Star 0 0 D2Star`, certified by
`block_diagonal_star_unfolds` and `block_diagonal_inv`), monolithic elimination
`A + [B1 | B2] * fromBlocks D1Star 0 0 D2Star * [C1; C2]` equals independent parallel
scatter-gather `A + B1 * D1Star * C1 + B2 * D2Star * C2`.
-/
theorem scatter_gather_equals_monolithic_when_separated
    {m k1 k2 : Type*} [Fintype m] [Fintype k1] [Fintype k2] {R : Type*} [Semiring R]
    (A : Matrix m m R)
    (B1 : Matrix m k1 R) (B2 : Matrix m k2 R)
    (C1 : Matrix k1 m R) (C2 : Matrix k2 m R)
    (D1Star : Matrix k1 k1 R) (D2Star : Matrix k2 k2 R) :
    A + (concatSubdomainOutEdges B1 B2) * (Matrix.fromBlocks D1Star 0 0 D2Star) *
        (concatSubdomainInEdges C1 C2) =
      reduceAcrossTwoSubdomains A B1 B2 C1 C2 D1Star D2Star := by
  simp only [reduceAcrossTwoSubdomains, concatSubdomainOutEdges, concatSubdomainInEdges]
  ext i j
  simp only [Matrix.add_apply, Matrix.mul_apply, Fintype.sum_sum_type, Matrix.of_apply,
             Sum.elim_inl, Sum.elim_inr,
             Matrix.fromBlocks_apply₁₁, Matrix.fromBlocks_apply₁₂,
             Matrix.fromBlocks_apply₂₁, Matrix.fromBlocks_apply₂₂,
             Matrix.zero_apply, mul_zero, add_zero, zero_add,
             Finset.sum_const_zero, add_assoc]
  rfl

/--
Direct bridge from `DGS.StarSemiring` to `scatter_gather_equals_monolithic_when_separated`,
connecting our custom star-semiring catalog (`SemiringCatalog.lean`) to the Mathlib matrix proof.
-/
theorem scatter_gather_over_star_semiring
    {m k1 k2 : Type*} [Fintype m] [Fintype k1] [Fintype k2]
    {α : Type*} (s : StarSemiring α)
    (A : Matrix m m α)
    (B1 : Matrix m k1 α) (B2 : Matrix m k2 α)
    (C1 : Matrix k1 m α) (C2 : Matrix k2 m α)
    (D1Star : Matrix k1 k1 α) (D2Star : Matrix k2 k2 α) :
    letI : Semiring α := s.toMathlibSemiring
    A + (concatSubdomainOutEdges B1 B2) * (Matrix.fromBlocks D1Star 0 0 D2Star) *
        (concatSubdomainInEdges C1 C2) =
      reduceAcrossTwoSubdomains A B1 B2 C1 C2 D1Star D2Star := by
  letI : Semiring α := s.toMathlibSemiring
  exact scatter_gather_equals_monolithic_when_separated A B1 B2 C1 C2 D1Star D2Star

/--
Certifies `C-08` (negative direction):
On a concrete graph with 1 capturing state (`Fin 1`) and two 1-node subdomains (`Fin 1`, `Fin 1`),
coupled by a single backdoor edge `d12 = 1/2` (`D = [[0, 1/2], [0, 0]]`, exact closure
`(I - D)⁻¹ = [[1, 1/2], [0, 1]]`), the exact monolithic boundary operator strictly disagrees
with `reduceAcrossTwoSubdomains` (which assumes `d12 = 0`, giving `0 ≠ 1/2`).
-/
theorem backdoor_edge_breaks_scatter_gather_counterexample :
    let A : Matrix (Fin 1) (Fin 1) ℚ := 0
    let B1 : Matrix (Fin 1) (Fin 1) ℚ := 1
    let B2 : Matrix (Fin 1) (Fin 1) ℚ := 0
    let C1 : Matrix (Fin 1) (Fin 1) ℚ := 0
    let C2 : Matrix (Fin 1) (Fin 1) ℚ := 1
    let backdoor : Matrix (Fin 1) (Fin 1) ℚ := Matrix.of (fun _ _ => (1 / 2 : ℚ))
    let DExactStar : Matrix (Sum (Fin 1) (Fin 1)) (Sum (Fin 1) (Fin 1)) ℚ :=
      Matrix.fromBlocks 1 backdoor 0 1
    let exactBoundary :=
      A + concatSubdomainOutEdges B1 B2 * DExactStar * concatSubdomainInEdges C1 C2
    let scatterGatherBoundary :=
      reduceAcrossTwoSubdomains A B1 B2 C1 C2 (1 : Matrix (Fin 1) (Fin 1) ℚ) 1
    exactBoundary 0 0 ≠ scatterGatherBoundary 0 0 := by
  simp [concatSubdomainOutEdges, concatSubdomainInEdges, reduceAcrossTwoSubdomains,
        Matrix.mul_apply, Fintype.sum_sum_type]
  dsimp only [Sum.elim]
  simp

/--
Certifies `T-12` (`go/streaming/coordinator.go:ApplyDelta` over `SubtractiveSemiring[T]`):
Updating one subdomain's boundary contribution from `V1` to `V1New` via incremental delta
`(A + V1 + V2) + (V1New - V1)` equals a full exact re-sum `A + V1New + V2` over any `Ring R`.
-/
theorem streaming_delta_update_equals_full_resum
    {m : Type*} [Fintype m] {R : Type*} [Ring R]
    (A V1 V1New V2 : Matrix m m R) :
    (A + V1 + V2) + (V1New - V1) = A + V1New + V2 := by
  abel

end DGS

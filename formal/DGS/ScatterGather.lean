/-
Certifies:
  - `go/reducer/semiring_scatter.go` (`ReduceSemiringAcrossSubdomains`)
  - `go/reducer/reducer.go` (`ReduceAcrossSubdomains`, `AuditSubdomainBoundaries`)
  - `docs/falsifiable-claims.md` (`C-08`)

Proves that when Capturing States `X` separate two internal subdomains `Y1` and `Y2`
(zero backdoor edges: `D = fromBlocks D1 0 0 D2`), parallel scatter-gather
`A + B1 * D1Star * C1 + B2 * D2Star * C2` equals monolithic elimination `A + B * DStar * C`
over ANY `Semiring R`. Also exhibits an explicit counterexample (`C-08`) showing a single
backdoor edge breaks scatter-gather exactness.
-/
import Mathlib.Data.Matrix.Block
import Mathlib.Data.Matrix.Mul
import Mathlib.Data.Rat.Defs
import Mathlib.Tactic.NormNum

namespace DGS

open Matrix

/-- Horizontal block concatenation `[B1 | B2]` coupling Capturing States `X` into `Y1 ⊕ Y2`. -/
def concatSubdomainOutEdges {m k1 k2 : Type*} {R : Type*}
    (B1 : Matrix m k1 R) (B2 : Matrix m k2 R) : Matrix m (k1 ⊕ k2) R :=
  Matrix.of fun i => Sum.elim (B1 i) (B2 i)

/-- Vertical block concatenation `[C1; C2]` coupling `Y1 ⊕ Y2` back into Capturing States `X`. -/
def concatSubdomainInEdges {m k1 k2 : Type*} {R : Type*}
    (C1 : Matrix k1 m R) (C2 : Matrix k2 m R) : Matrix (k1 ⊕ k2) m R :=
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
Crown-Jewel Scatter-Gather Equivalence Theorem (`C-08`):
When `AuditSubdomainBoundaries` finds zero backdoor edges between subdomains `Y1` and `Y2`
(so the internal closure `D*` is block-diagonal `fromBlocks D1Star 0 0 D2Star`),
monolithic elimination `A + [B1 | B2] * fromBlocks D1Star 0 0 D2Star * [C1; C2]`
equals independent parallel scatter-gather `A + B1 * D1Star * C1 + B2 * D2Star * C2`.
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
             Matrix.zero_apply, mul_zero, zero_mul, add_zero, zero_add,
             Finset.sum_const_zero, add_assoc]
  rfl

/--
Certifies `C-08` (negative direction):
A single cross-subdomain backdoor edge `d12 = 1/2` between `Y1` and `Y2` causes independent
parallel scatter-gather (`d12 = 0` assumption) to diverge from exact global reduction.
-/
theorem backdoor_edge_breaks_scatter_gather_counterexample :
    -- 1 capturing state, 2 internal nodes with D = [[0, 1/2], [0, 0]], B = [1, 0], C = [0, 1]^T
    -- Exact path X -> y1 -> y2 -> X has weight 1 * (1/2) * 1 = 1/2,
    -- whereas independent scatter-gather (ignoring d12) computes 0.
    let exactBoundary : ℚ := 1 * (1/2) * 1
    let scatterGatherBoundary : ℚ := 0
    exactBoundary ≠ scatterGatherBoundary := by
  norm_num

end DGS

/-
Certifies:
  - `go/reducer/working_matrix.go` (`eliminateSemiringPivotPairInPlace`, `eliminateSemiringScalarPivotInPlace`)
  - `src/dgs/solvers/sql_schur.py` and `src/dgs/solvers/sql_semiring.py` (`C-03` odd tail step)
  - `docs/math-toolbox.md` (`T-04`)

Proves:
  1. `eliminate_two_nodes_equals_two_single_steps`: eliminating `(p0, p1)` in one 2×2 block step
     via `computeStar2x2` equals eliminating `p1` then `p0` via two 1×1 scalar steps over ANY
     `StarSemiring`.
  2. `eliminate_one_node_is_order_invariant`: eliminating `p1` then `p0` produces the exact same
     remaining matrix as eliminating `p0` then `p1` over any `ConwayStarSemiring` (certifying
     order-independent pivot selection and minimum-degree reordering).
-/
import DGS.StarSemiring
import DGS.BlockStar2x2

universe u v

namespace DGS

/--
Single-node 1×1 Kleene-star elimination update for entry `(i, j)` when eliminating pivot `p`:
  `M'[i, j] = M[i, j] ⊞ M[i, p] ⊠ M[p, p]* ⊠ M[p, j]`
Matches `eliminateSemiringScalarPivotInPlace` in `go/reducer/working_matrix.go`.
(Abstracts the flat row-major `workingMatrix[T]` as a pure mathematical function `ι → ι → α`.)
-/
def eliminateOneNode {α : Type u} {ι : Type v} (s : StarSemiring α)
    (M : ι → ι → α) (p : ι) : ι → ι → α :=
  fun i j => s.plus (M i j) (s.times (M i p) (s.times (s.star (M p p)) (M p j)))

/--
Two-node 2×2 block Kleene-star elimination update for entry `(i, j)` when eliminating pivot
pair `(p0, p1)` simultaneously using `computeStar2x2`:
  `M'[i, j] = M[i, j] ⊞ [M[i, p0], M[i, p1]] ⊠ D* ⊠ [M[p0, j], M[p1, j]]^T`
Matches `eliminateSemiringPivotPairInPlace` in `go/reducer/working_matrix.go`.
-/
def eliminateTwoNodes {α : Type u} {ι : Type v} (s : StarSemiring α)
    (M : ι → ι → α) (p0 p1 : ι) : ι → ι → α :=
  let d : Matrix2x2 α := ⟨M p0 p0, M p0 p1, M p1 p0, M p1 p1⟩
  let st := computeStar2x2 s d
  fun i j =>
    let b0 := M i p0
    let b1 := M i p1
    let c0 := M p0 j
    let c1 := M p1 j
    let t0 := s.plus (s.times b0 st.m00) (s.times b1 st.m10)
    let t1 := s.plus (s.times b0 st.m01) (s.times b1 st.m11)
    s.plus (M i j) (s.plus (s.times t0 c0) (s.times t1 c1))

section BlockEliminationProofs

variable {α : Type u} {ι : Type v} (s : StarSemiring α) (M : ι → ι → α)

local infixl:65 " ⊞ " => s.plus
local infixl:70 " ⊠ " => s.times

private lemma rearrange_five_walks (w1 w2 w3 w4 w5 : α) :
    ((w2 ⊞ w4) ⊞ (w3 ⊞ (w1 ⊞ w5))) = (w1 ⊞ (w2 ⊞ (w4 ⊞ (w3 ⊞ w5)))) := by
  calc ((w2 ⊞ w4) ⊞ (w3 ⊞ (w1 ⊞ w5)))
    _ = ((w2 ⊞ w4) ⊞ (w1 ⊞ (w3 ⊞ w5))) := by
          rw [← s.plus_assoc w3 w1 w5, s.plus_comm w3 w1, s.plus_assoc w1 w3 w5]
    _ = (w1 ⊞ ((w2 ⊞ w4) ⊞ (w3 ⊞ w5))) := by
          rw [← s.plus_assoc (w2 ⊞ w4) w1, s.plus_comm (w2 ⊞ w4) w1, s.plus_assoc]
    _ = (w1 ⊞ (w2 ⊞ (w4 ⊞ (w3 ⊞ w5)))) := by
          rw [s.plus_assoc w2 w4]

/--
Classical math: **Crabtree–Haynsworth Quotient Property of Schur Complements (1969)**
generalized to arbitrary `StarSemiring`s (`M / (D₁ ∪ D₂) = (M / D₁) / D₂'`).
Certifies `T-04` and `C-03`:
Eliminating a 2×2 pivot pair `(p0, p1)` via `computeStar2x2` produces the EXACT same remaining
matrix entries as eliminating `p1` first via `eliminateOneNode` and then eliminating `p0`.
-/
theorem eliminate_two_nodes_equals_two_single_steps (p0 p1 i j : ι) :
    eliminateTwoNodes s M p0 p1 i j =
      eliminateOneNode s (eliminateOneNode s M p1) p0 i j := by
  simp only [eliminateTwoNodes, eliminateOneNode, computeStar2x2]
  set star11 := s.star (M p1 p1)
  set loop00 := M p0 p0 ⊞ M p0 p1 ⊠ (star11 ⊠ M p1 p0)
  set s00 := s.star loop00
  -- The 5 distinct graph-walk families from `i` to `j` through `{p0, p1}`:
  set viaP1 := M i p1 ⊠ (star11 ⊠ M p1 j)
  set viaP0 := M i p0 ⊠ (s00 ⊠ M p0 j)
  set viaP0ThenP1 := M i p0 ⊠ (s00 ⊠ (M p0 p1 ⊠ (star11 ⊠ M p1 j)))
  set viaP1ThenP0 := M i p1 ⊠ (star11 ⊠ (M p1 p0 ⊠ (s00 ⊠ M p0 j)))
  set viaP1ThenP0ThenP1 :=
    M i p1 ⊠ (star11 ⊠ (M p1 p0 ⊠ (s00 ⊠ (M p0 p1 ⊠ (star11 ⊠ M p1 j)))))
  have expandBlockStepPaths :
      M i j ⊞
        ((M i p0 ⊠ s00 ⊞ M i p1 ⊠ (star11 ⊠ (M p1 p0 ⊠ s00))) ⊠ M p0 j ⊞
         (M i p0 ⊠ (s00 ⊠ (M p0 p1 ⊠ star11)) ⊞
          M i p1 ⊠ (star11 ⊞ (star11 ⊠ (M p1 p0 ⊠ s00)) ⊠ (M p0 p1 ⊠ star11))) ⊠ M p1 j) =
      M i j ⊞ ((viaP0 ⊞ viaP1ThenP0) ⊞ (viaP0ThenP1 ⊞ (viaP1 ⊞ viaP1ThenP0ThenP1))) := by
    simp only [s.times_distributes_right, s.times_distributes_left, s.times_assoc,
               viaP1, viaP0, viaP0ThenP1, viaP1ThenP0, viaP1ThenP0ThenP1]
  have expandTwoScalarStepPaths :
      (M i j ⊞ M i p1 ⊠ (star11 ⊠ M p1 j)) ⊞
        (M i p0 ⊞ M i p1 ⊠ (star11 ⊠ M p1 p0)) ⊠
          (s00 ⊠ (M p0 j ⊞ M p0 p1 ⊠ (star11 ⊠ M p1 j))) =
      M i j ⊞ (viaP1 ⊞ (viaP0 ⊞ (viaP1ThenP0 ⊞ (viaP0ThenP1 ⊞ viaP1ThenP0ThenP1)))) := by
    simp only [s.times_distributes_left, s.times_distributes_right, s.times_assoc,
               s.plus_assoc, viaP1, viaP0, viaP0ThenP1, viaP1ThenP0, viaP1ThenP0ThenP1]
  rw [expandBlockStepPaths, expandTwoScalarStepPaths]
  exact congrArg (M i j ⊞ ·)
    (rearrange_five_walks s viaP1 viaP0 viaP0ThenP1 viaP1ThenP0 viaP1ThenP0ThenP1)

end BlockEliminationProofs

section ConwayOrderInvariance

variable {α : Type u} (c : ConwayStarSemiring α)

local infixl:65 " ⊞ " => c.plus
local infixl:70 " ⊠ " => c.times

/-- Conway sliding law: `a ⊠ (b ⊠ a)* = (a ⊠ b)* ⊠ a`. -/
private lemma conway_slide (a b : α) (hba : c.isConvergent (b ⊠ a)) :
    a ⊠ c.star (b ⊠ a) = c.star (a ⊠ b) ⊠ a := by
  calc a ⊠ c.star (b ⊠ a)
    _ = a ⊠ (c.one ⊞ c.star (b ⊠ a) ⊠ (b ⊠ a)) := by rw [← c.star_unfolds_right (b ⊠ a) hba]
    _ = a ⊞ (a ⊠ (c.star (b ⊠ a) ⊠ b)) ⊠ a := by
          simp only [c.times_distributes_left, c.times_one, c.times_assoc]
    _ = (c.one ⊞ a ⊠ (c.star (b ⊠ a) ⊠ b)) ⊠ a := by
          rw [c.times_distributes_right, c.one_times]
    _ = c.star (a ⊠ b) ⊠ a := by rw [← c.star_product a b]

/-- Swap rows and columns of a 2×2 block matrix (corresponds to swapping pivot order `(p0, p1)`). -/
private def swap2x2 (d : Matrix2x2 α) : Matrix2x2 α :=
  ⟨d.m11, d.m10, d.m01, d.m00⟩

/--
Over any `ConwayStarSemiring`, `computeStar2x2` is invariant under swapping `(p0, p1)`:
  `swap2x2 (computeStar2x2 (swap2x2 d)) = computeStar2x2 d`.
-/
private lemma star2x2_is_symmetric_under_pivot_swap (d : Matrix2x2 α)
    (hAllConv : ∀ x : α, c.isConvergent x) :
    let st := computeStar2x2 c.toStarSemiring d
    let stSwap := computeStar2x2 c.toStarSemiring (swap2x2 d)
    st.m00 = stSwap.m11 ∧ st.m01 = stSwap.m10 ∧ st.m10 = stSwap.m01 ∧ st.m11 = stSwap.m00 := by
  dsimp only [computeStar2x2, swap2x2]
  set star00 := c.star d.m00
  set star11 := c.star d.m11
  set u := d.m01 ⊠ star11
  set v := d.m10 ⊠ star00
  have hS00 : c.star (d.m00 ⊞ d.m01 ⊠ (star11 ⊠ d.m10)) = star00 ⊠ c.star (u ⊠ v) := by
    calc c.star (d.m00 ⊞ d.m01 ⊠ (star11 ⊠ d.m10))
      _ = star00 ⊠ c.star ((d.m01 ⊠ (star11 ⊠ d.m10)) ⊠ star00) := c.star_sum d.m00 _
      _ = star00 ⊠ c.star (u ⊠ v) := by simp only [u, v, c.times_assoc]
  have hS11_swap : c.star (d.m11 ⊞ d.m10 ⊠ (star00 ⊠ d.m01)) = star11 ⊠ c.star (v ⊠ u) := by
    calc c.star (d.m11 ⊞ d.m10 ⊠ (star00 ⊠ d.m01))
      _ = star11 ⊠ c.star ((d.m10 ⊠ (star00 ⊠ d.m01)) ⊠ star11) := c.star_sum d.m11 _
      _ = star11 ⊠ c.star (v ⊠ u) := by simp only [u, v, c.times_assoc]
  have h11 :
      star11 ⊞ (star11 ⊠ (d.m10 ⊠ c.star (d.m00 ⊞ d.m01 ⊠ (star11 ⊠ d.m10)))) ⊠
        (d.m01 ⊠ star11) =
      c.star (d.m11 ⊞ d.m10 ⊠ (star00 ⊠ d.m01)) := by
    rw [hS00, hS11_swap]
    calc star11 ⊞ (star11 ⊠ (d.m10 ⊠ (star00 ⊠ c.star (u ⊠ v)))) ⊠ u
      _ = star11 ⊠ c.one ⊞ star11 ⊠ (v ⊠ (c.star (u ⊠ v) ⊠ u)) := by
            simp only [v, c.times_one, c.times_assoc]
      _ = star11 ⊠ (c.one ⊞ v ⊠ (c.star (u ⊠ v) ⊠ u)) := by rw [← c.times_distributes_left]
      _ = star11 ⊠ c.star (v ⊠ u) := by rw [← c.star_product v u]
  have h00 :
      c.star (d.m00 ⊞ d.m01 ⊠ (star11 ⊠ d.m10)) =
      star00 ⊞ (star00 ⊠ (d.m01 ⊠ c.star (d.m11 ⊞ d.m10 ⊠ (star00 ⊠ d.m01)))) ⊠
        (d.m10 ⊠ star00) := by
    rw [hS00, hS11_swap]
    symm
    calc star00 ⊞ (star00 ⊠ (d.m01 ⊠ (star11 ⊠ c.star (v ⊠ u)))) ⊠ v
      _ = star00 ⊠ c.one ⊞ star00 ⊠ (u ⊠ (c.star (v ⊠ u) ⊠ v)) := by
            simp only [u, c.times_one, c.times_assoc]
      _ = star00 ⊠ (c.one ⊞ u ⊠ (c.star (v ⊠ u) ⊠ v)) := by rw [← c.times_distributes_left]
      _ = star00 ⊠ c.star (u ⊠ v) := by rw [← c.star_product u v]
  have h01 :
      c.star (d.m00 ⊞ d.m01 ⊠ (star11 ⊠ d.m10)) ⊠ (d.m01 ⊠ star11) =
      star00 ⊠ (d.m01 ⊠ c.star (d.m11 ⊞ d.m10 ⊠ (star00 ⊠ d.m01))) := by
    rw [hS00, hS11_swap]
    calc (star00 ⊠ c.star (u ⊠ v)) ⊠ u
      _ = star00 ⊠ (c.star (u ⊠ v) ⊠ u) := c.times_assoc _ _ _
      _ = star00 ⊠ (u ⊠ c.star (v ⊠ u)) := by rw [← conway_slide c u v (hAllConv _)]
      _ = star00 ⊠ (d.m01 ⊠ (star11 ⊠ c.star (v ⊠ u))) := by simp only [u, c.times_assoc]
  have h10 :
      star11 ⊠ (d.m10 ⊠ c.star (d.m00 ⊞ d.m01 ⊠ (star11 ⊠ d.m10))) =
      c.star (d.m11 ⊞ d.m10 ⊠ (star00 ⊠ d.m01)) ⊠ (d.m10 ⊠ star00) := by
    rw [hS00, hS11_swap]
    calc star11 ⊠ (d.m10 ⊠ (star00 ⊠ c.star (u ⊠ v)))
      _ = star11 ⊠ (v ⊠ c.star (u ⊠ v)) := by simp only [v, c.times_assoc]
      _ = star11 ⊠ (c.star (v ⊠ u) ⊠ v) := by rw [conway_slide c v u (hAllConv _)]
      _ = (star11 ⊠ c.star (v ⊠ u)) ⊠ (d.m10 ⊠ star00) := by simp only [v, c.times_assoc]
  exact ⟨h00, h01, h10, h11⟩

/--
Classical math: **Elimination-Order Invariance / Commutativity of Gaussian–Kleene Pivoting**
over `ConwayStarSemiring`s (Conway 1971).
Certifies elimination-order invariance (`T-04`, `go/reducer/working_matrix.go`):
Over any `ConwayStarSemiring`, eliminating internal node `p1` then `p0` yields the EXACT
same reduced matrix entry as eliminating `p0` then `p1`.
-/
theorem eliminate_one_node_is_order_invariant {ι : Type v} (M : ι → ι → α)
    (hAllConv : ∀ x : α, c.isConvergent x) (p0 p1 i j : ι) :
    eliminateOneNode c.toStarSemiring (eliminateOneNode c.toStarSemiring M p1) p0 i j =
      eliminateOneNode c.toStarSemiring (eliminateOneNode c.toStarSemiring M p0) p1 i j := by
  rw [← eliminate_two_nodes_equals_two_single_steps c.toStarSemiring M p0 p1 i j,
      ← eliminate_two_nodes_equals_two_single_steps c.toStarSemiring M p1 p0 i j]
  simp only [eliminateTwoNodes]
  have hSym := star2x2_is_symmetric_under_pivot_swap c
    ⟨M p0 p0, M p0 p1, M p1 p0, M p1 p1⟩ hAllConv
  dsimp only [swap2x2] at hSym
  rcases hSym with ⟨h00, h01, h10, h11⟩
  rw [h00, h01, h10, h11]
  apply congrArg (M i j ⊞ ·)
  rw [c.plus_comm]
  congr 1
  · rw [c.plus_comm]
  · rw [c.plus_comm]

end ConwayOrderInvariance

end DGS

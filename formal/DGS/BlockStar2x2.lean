/-
Certifies:
  - `go/semiring/schur.go` (`Star2x2[T]`)
  - `src/dgs/solvers/sql_semiring.py` (`_eliminate_2x2`)
  - `docs/math-toolbox.md` (`T-04`) and `docs/falsifiable-claims.md` (`C-12`)

Proves:
  1. `star2x2_satisfies_left_unfolding`: `D* = I ⊕ D ⊗ D*` over ANY `StarSemiring`
     (no commutativity of `⊗`, no idempotency of `⊕`), decomposed into 4 per-entry lemmas.
  2. `star2x2_satisfies_right_unfolding`: `D* = I ⊕ D* ⊗ D` over ANY `StarSemiring`,
     decomposed into 4 matching per-entry lemmas.
  3. `star2x2_naive_formula_double_counts_counterexample`: on strictly convergent
     `D = [[0, 1/3], [1/3, 1/3]]`, `computeStar2x2` gives the exact inverse `(I - D)⁻¹`,
     whereas the naive idempotent formula `s11 = (d11 ⊕ d10 ⊗ s00 ⊗ d01)*` diverges (`15/8 ≠ 9/5`).
-/
import DGS.StarSemiring
import DGS.SemiringCatalog

universe u

namespace DGS

/-- A 2×2 block matrix `[[d00, d01], [d10, d11]]` with entries in `α`. -/
@[ext]
structure Matrix2x2 (α : Type u) where
  m00 : α
  m01 : α
  m10 : α
  m11 : α
  deriving DecidableEq

/-- The 2×2 identity matrix `[[1, 0], [0, 1]]` over a `StarSemiring`. -/
def identity2x2 {α : Type u} (s : StarSemiring α) : Matrix2x2 α :=
  ⟨s.one, s.zero, s.zero, s.one⟩

/-- Entrywise 2×2 matrix addition `A ⊕ B`. -/
def matrixPlus2x2 {α : Type u} (s : StarSemiring α) (a b : Matrix2x2 α) : Matrix2x2 α :=
  ⟨s.plus a.m00 b.m00, s.plus a.m01 b.m01, s.plus a.m10 b.m10, s.plus a.m11 b.m11⟩

/-- Standard 2×2 matrix multiplication `A ⊗ B` preserving non-commutative `times` order. -/
def matrixTimes2x2 {α : Type u} (s : StarSemiring α) (a b : Matrix2x2 α) : Matrix2x2 α :=
  { m00 := s.plus (s.times a.m00 b.m00) (s.times a.m01 b.m10)
    m01 := s.plus (s.times a.m00 b.m01) (s.times a.m01 b.m11)
    m10 := s.plus (s.times a.m10 b.m00) (s.times a.m11 b.m10)
    m11 := s.plus (s.times a.m10 b.m01) (s.times a.m11 b.m11) }

/--
Classical math: **Lehmann–Conway 2×2 Block Kleene-Star / Schur-Complement Matrix Closure**
(non-idempotent, non-commutative).
Exact 2×2 Kleene-star closure matching `go/semiring/schur.go:Star2x2`:
  star11 = d11*
  loop00 = d00 ⊕ d01 ⊗ star11 ⊗ d10
  s00    = loop00*
  s01    = s00 ⊗ d01 ⊗ star11
  s10    = star11 ⊗ d10 ⊗ s00
  s11    = star11 ⊕ s10 ⊗ d01 ⊗ star11
-/
def computeStar2x2 {α : Type u} (s : StarSemiring α) (d : Matrix2x2 α) : Matrix2x2 α :=
  let star11 := s.star d.m11
  let loop00 := s.plus d.m00 (s.times d.m01 (s.times star11 d.m10))
  let s00 := s.star loop00
  let s01 := s.times s00 (s.times d.m01 star11)
  let s10 := s.times star11 (s.times d.m10 s00)
  let s11 := s.plus star11 (s.times s10 (s.times d.m01 star11))
  ⟨s00, s01, s10, s11⟩

section Star2x2Unfolding

variable {α : Type u} (s : StarSemiring α) (d : Matrix2x2 α)

local infixl:65 " ⊕ " => s.plus
local infixl:70 " ⊗ " => s.times

-- ---- Left-unfolding per-entry helper lemmas (`D* = I ⊕ D ⊗ D*`) ----

private lemma star2x2_entry00_unfolds_left
    (hLoop00 : s.isConvergent (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))) :
    let st := computeStar2x2 s d
    st.m00 = s.one ⊕ (d.m00 ⊗ st.m00 ⊕ d.m01 ⊗ st.m10) := by
  dsimp only [computeStar2x2]
  have hs00 := s.star_unfolds_left _ hLoop00
  calc s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))
    _ = s.one ⊕ (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10)) ⊗
          s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10)) := hs00
    _ = s.one ⊕ (d.m00 ⊗ s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10)) ⊕
          d.m01 ⊗ (s.star d.m11 ⊗ (d.m10 ⊗
            s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))))) := by
          simp only [s.times_distributes_right, s.times_assoc]

private lemma star2x2_entry10_unfolds_left (hD11 : s.isConvergent d.m11) :
    let st := computeStar2x2 s d
    st.m10 = d.m10 ⊗ st.m00 ⊕ d.m11 ⊗ st.m10 := by
  dsimp only [computeStar2x2]
  set s00 := s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))
  have hstar11 := s.star_unfolds_left d.m11 hD11
  calc s.star d.m11 ⊗ (d.m10 ⊗ s00)
    _ = (s.one ⊕ d.m11 ⊗ s.star d.m11) ⊗ (d.m10 ⊗ s00) := by rw [← hstar11]
    _ = d.m10 ⊗ s00 ⊕ d.m11 ⊗ (s.star d.m11 ⊗ (d.m10 ⊗ s00)) := by
          rw [s.times_distributes_right, s.one_times, s.times_assoc]

private lemma star2x2_entry01_unfolds_left
    (hLoop00 : s.isConvergent (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))) :
    let st := computeStar2x2 s d
    st.m01 = d.m00 ⊗ st.m01 ⊕ d.m01 ⊗ st.m11 := by
  have heq00 := star2x2_entry00_unfolds_left s d hLoop00
  dsimp only [computeStar2x2] at heq00 ⊢
  set star11 := s.star d.m11
  set s00 := s.star (d.m00 ⊕ d.m01 ⊗ (star11 ⊗ d.m10))
  set s10 := star11 ⊗ (d.m10 ⊗ s00)
  calc s00 ⊗ (d.m01 ⊗ star11)
    _ = (s.one ⊕ (d.m00 ⊗ s00 ⊕ d.m01 ⊗ s10)) ⊗ (d.m01 ⊗ star11) := by rw [← heq00]
    _ = d.m01 ⊗ star11 ⊕ (d.m00 ⊗ (s00 ⊗ (d.m01 ⊗ star11)) ⊕
          d.m01 ⊗ (s10 ⊗ (d.m01 ⊗ star11))) := by
          simp only [s.times_distributes_right, s.one_times, s.times_assoc]
    _ = d.m00 ⊗ (s00 ⊗ (d.m01 ⊗ star11)) ⊕
          (d.m01 ⊗ star11 ⊕ d.m01 ⊗ (s10 ⊗ (d.m01 ⊗ star11))) := by
          rw [← s.plus_assoc, s.plus_comm (d.m01 ⊗ star11), s.plus_assoc]
    _ = d.m00 ⊗ (s00 ⊗ (d.m01 ⊗ star11)) ⊕
          d.m01 ⊗ (star11 ⊕ s10 ⊗ (d.m01 ⊗ star11)) := by
          rw [← s.times_distributes_left]

private lemma star2x2_entry11_unfolds_left (hD11 : s.isConvergent d.m11) :
    let st := computeStar2x2 s d
    st.m11 = s.one ⊕ (d.m10 ⊗ st.m01 ⊕ d.m11 ⊗ st.m11) := by
  have heq10 := star2x2_entry10_unfolds_left s d hD11
  dsimp only [computeStar2x2] at heq10 ⊢
  set star11 := s.star d.m11
  set s00 := s.star (d.m00 ⊕ d.m01 ⊗ (star11 ⊗ d.m10))
  set s10 := star11 ⊗ (d.m10 ⊗ s00)
  have hstar11 := s.star_unfolds_left d.m11 hD11
  calc star11 ⊕ s10 ⊗ (d.m01 ⊗ star11)
    _ = (s.one ⊕ d.m11 ⊗ star11) ⊕ (d.m10 ⊗ s00 ⊕ d.m11 ⊗ s10) ⊗ (d.m01 ⊗ star11) := by
          rw [← hstar11, ← heq10]
    _ = s.one ⊕ (d.m11 ⊗ star11 ⊕
          (d.m10 ⊗ (s00 ⊗ (d.m01 ⊗ star11)) ⊕ d.m11 ⊗ (s10 ⊗ (d.m01 ⊗ star11)))) := by
          simp only [s.plus_assoc, s.times_distributes_right, s.times_assoc]
    _ = s.one ⊕ (d.m10 ⊗ (s00 ⊗ (d.m01 ⊗ star11)) ⊕
          (d.m11 ⊗ star11 ⊕ d.m11 ⊗ (s10 ⊗ (d.m01 ⊗ star11)))) := by
          rw [← s.plus_assoc (d.m11 ⊗ star11), s.plus_comm (d.m11 ⊗ star11), s.plus_assoc]
    _ = s.one ⊕ (d.m10 ⊗ (s00 ⊗ (d.m01 ⊗ star11)) ⊕
          d.m11 ⊗ (star11 ⊕ s10 ⊗ (d.m01 ⊗ star11))) := by
          rw [← s.times_distributes_left]

/--
Certifies `T-04`: Left Kleene-star fixed-point theorem for `computeStar2x2` (`D* = I ⊕ D ⊗ D*`)
over ANY `StarSemiring` (no commutativity of `⊗`, no idempotency of `⊕`).
-/
theorem star2x2_satisfies_left_unfolding
    (hD11 : s.isConvergent d.m11)
    (hLoop00 : s.isConvergent (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))) :
    computeStar2x2 s d =
      matrixPlus2x2 s (identity2x2 s) (matrixTimes2x2 s d (computeStar2x2 s d)) := by
  ext
  · exact star2x2_entry00_unfolds_left s d hLoop00
  · simp only [matrixPlus2x2, identity2x2, matrixTimes2x2, s.zero_plus]
    exact star2x2_entry01_unfolds_left s d hLoop00
  · simp only [matrixPlus2x2, identity2x2, matrixTimes2x2, s.zero_plus]
    exact star2x2_entry10_unfolds_left s d hD11
  · exact star2x2_entry11_unfolds_left s d hD11

-- ---- Right-unfolding per-entry helper lemmas (`D* = I ⊕ D* ⊗ D`) ----

private lemma star2x2_entry00_unfolds_right
    (hLoop00 : s.isConvergent (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))) :
    let st := computeStar2x2 s d
    st.m00 = s.one ⊕ (st.m00 ⊗ d.m00 ⊕ st.m01 ⊗ d.m10) := by
  dsimp only [computeStar2x2]
  have hs00 := s.star_unfolds_right _ hLoop00
  calc s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))
    _ = s.one ⊕ s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10)) ⊗
          (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10)) := hs00
    _ = s.one ⊕ (s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10)) ⊗ d.m00 ⊕
          s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10)) ⊗ (d.m01 ⊗ s.star d.m11) ⊗
            d.m10) := by
          simp only [s.times_distributes_left, s.times_assoc]

private lemma star2x2_entry01_unfolds_right (hD11 : s.isConvergent d.m11) :
    let st := computeStar2x2 s d
    st.m01 = st.m00 ⊗ d.m01 ⊕ st.m01 ⊗ d.m11 := by
  dsimp only [computeStar2x2]
  set s00 := s.star (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))
  have hstar11 := s.star_unfolds_right d.m11 hD11
  calc s00 ⊗ (d.m01 ⊗ s.star d.m11)
    _ = s00 ⊗ (d.m01 ⊗ (s.one ⊕ s.star d.m11 ⊗ d.m11)) := by rw [← hstar11]
    _ = s00 ⊗ d.m01 ⊕ (s00 ⊗ (d.m01 ⊗ s.star d.m11)) ⊗ d.m11 := by
          simp only [s.times_distributes_left, s.times_one, s.times_assoc]

private lemma star2x2_entry10_unfolds_right
    (hLoop00 : s.isConvergent (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))) :
    let st := computeStar2x2 s d
    st.m10 = st.m10 ⊗ d.m00 ⊕ st.m11 ⊗ d.m10 := by
  have heq00 := star2x2_entry00_unfolds_right s d hLoop00
  dsimp only [computeStar2x2] at heq00 ⊢
  set star11 := s.star d.m11
  set s00 := s.star (d.m00 ⊕ d.m01 ⊗ (star11 ⊗ d.m10))
  set s01 := s00 ⊗ (d.m01 ⊗ star11)
  set s10 := star11 ⊗ (d.m10 ⊗ s00)
  calc star11 ⊗ (d.m10 ⊗ s00)
    _ = star11 ⊗ (d.m10 ⊗ (s.one ⊕ (s00 ⊗ d.m00 ⊕ s01 ⊗ d.m10))) := by rw [← heq00]
    _ = star11 ⊗ d.m10 ⊕ (s10 ⊗ d.m00 ⊕ (s10 ⊗ (d.m01 ⊗ star11)) ⊗ d.m10) := by
          simp only [s01, s10, s.times_distributes_left, s.times_one, s.times_assoc]
    _ = s10 ⊗ d.m00 ⊕ (star11 ⊗ d.m10 ⊕ (s10 ⊗ (d.m01 ⊗ star11)) ⊗ d.m10) := by
          rw [← s.plus_assoc, s.plus_comm (star11 ⊗ d.m10), s.plus_assoc]
    _ = s10 ⊗ d.m00 ⊕ (star11 ⊕ s10 ⊗ (d.m01 ⊗ star11)) ⊗ d.m10 := by
          rw [← s.times_distributes_right]

private lemma star2x2_entry11_unfolds_right (hD11 : s.isConvergent d.m11) :
    let st := computeStar2x2 s d
    st.m11 = s.one ⊕ (st.m10 ⊗ d.m01 ⊕ st.m11 ⊗ d.m11) := by
  dsimp only [computeStar2x2]
  set star11 := s.star d.m11
  set s00 := s.star (d.m00 ⊕ d.m01 ⊗ (star11 ⊗ d.m10))
  set s10 := star11 ⊗ (d.m10 ⊗ s00)
  have hstar11 : star11 = s.one ⊕ star11 ⊗ d.m11 := s.star_unfolds_right d.m11 hD11
  calc star11 ⊕ s10 ⊗ (d.m01 ⊗ star11)
    _ = (s.one ⊕ star11 ⊗ d.m11) ⊕ s10 ⊗ (d.m01 ⊗ (s.one ⊕ star11 ⊗ d.m11)) := by
          conv_lhs => rw [hstar11]
    _ = s.one ⊕ (star11 ⊗ d.m11 ⊕
          (s10 ⊗ d.m01 ⊕ (s10 ⊗ (d.m01 ⊗ star11)) ⊗ d.m11)) := by
          simp only [s.plus_assoc, s.times_distributes_left, s.times_one, s.times_assoc]
    _ = s.one ⊕ (s10 ⊗ d.m01 ⊕
          (star11 ⊗ d.m11 ⊕ (s10 ⊗ (d.m01 ⊗ star11)) ⊗ d.m11)) := by
          rw [← s.plus_assoc (star11 ⊗ d.m11), s.plus_comm (star11 ⊗ d.m11), s.plus_assoc]
    _ = s.one ⊕ (s10 ⊗ d.m01 ⊕ (star11 ⊕ s10 ⊗ (d.m01 ⊗ star11)) ⊗ d.m11) := by
          rw [← s.times_distributes_right]

/--
Certifies `T-04`: Right Kleene-star fixed-point theorem for `computeStar2x2` (`D* = I ⊕ D* ⊗ D`)
over ANY `StarSemiring` (no commutativity of `⊗`, no idempotency of `⊕`).
-/
theorem star2x2_satisfies_right_unfolding
    (hD11 : s.isConvergent d.m11)
    (hLoop00 : s.isConvergent (d.m00 ⊕ d.m01 ⊗ (s.star d.m11 ⊗ d.m10))) :
    computeStar2x2 s d =
      matrixPlus2x2 s (identity2x2 s) (matrixTimes2x2 s (computeStar2x2 s d) d) := by
  ext
  · exact star2x2_entry00_unfolds_right s d hLoop00
  · simp only [matrixPlus2x2, identity2x2, matrixTimes2x2, s.zero_plus]
    exact star2x2_entry01_unfolds_right s d hD11
  · simp only [matrixPlus2x2, identity2x2, matrixTimes2x2, s.zero_plus]
    exact star2x2_entry10_unfolds_right s d hLoop00
  · exact star2x2_entry11_unfolds_right s d hD11

end Star2x2Unfolding

/--
Certifies `T-04` and `C-12`: on strictly convergent `D = [[0, 1/3], [1/3, 1/3]]` over `ℚ`:
  1. `computeStar2x2` yields `[[6/5, 3/5], [3/5, 9/5]]`, satisfying `D* = I + D * D*`.
  2. The naive idempotent formula `naiveS11 = (d11 + d10 * s00 * d01)*` evaluates to `15/8 ≠ 9/5`
     because it double-counts excursions through `d11`.
-/
theorem star2x2_naive_formula_double_counts_counterexample :
    let d : Matrix2x2 ℚ := ⟨0, 1/3, 1/3, 1/3⟩
    let res := computeStar2x2 exactRationalField d
    let naiveS11 := exactRationalField.star (d.m11 + d.m10 * res.m00 * d.m01)
    res = ⟨6/5, 3/5, 3/5, 9/5⟩ ∧
      res = matrixPlus2x2 exactRationalField (identity2x2 exactRationalField)
              (matrixTimes2x2 exactRationalField d res) ∧
      naiveS11 ≠ res.m11 := by
  simp only [computeStar2x2, exactRationalField, matrixPlus2x2, identity2x2, matrixTimes2x2,
             Matrix2x2.mk.injEq]
  norm_num

end DGS

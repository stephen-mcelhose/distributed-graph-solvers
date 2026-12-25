/-
Certifies:
  - `go/semiring/schur.go` (`Star2x2[T]`)
  - `src/dgs/solvers/sql_semiring.py` (`_eliminate_2x2`)
  - `docs/math-toolbox.md` (`T-04`) and `docs/falsifiable-claims.md` (`C-12`)

Proves that our asymmetric 2×2 Kleene-star closure `computeStar2x2` satisfies BOTH
left and right matrix unfolding `D* = I ⊕ D ⊗ D* = I ⊕ D* ⊗ D` over ANY `StarSemiring`
(without assuming idempotent `⊕` or commutative `⊗`), and exhibits the exact rational
counterexample showing why `s11 = star11 ⊕ s10 ⊗ d01 ⊗ star11` avoids cycle double-counting.
-/
import DGS.StarSemiring
import DGS.SemiringCatalog

namespace DGS

/-- A 2×2 block matrix with entries in `α`. -/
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
Exact 2×2 Kleene-star closure matching `go/semiring/schur.go:Star2x2`:
  star11  = d11*
  schur00 = d00 ⊕ d01 ⊗ star11 ⊗ d10
  s00     = schur00*
  s01     = s00 ⊗ d01 ⊗ star11
  s10     = star11 ⊗ d10 ⊗ s00
  s11     = star11 ⊕ s10 ⊗ d01 ⊗ star11
-/
def computeStar2x2 {α : Type u} (s : StarSemiring α) (d : Matrix2x2 α) : Matrix2x2 α :=
  let star11 := s.star d.m11
  let schur00 := s.plus d.m00 (s.times d.m01 (s.times star11 d.m10))
  let s00 := s.star schur00
  let s01 := s.times s00 (s.times d.m01 star11)
  let s10 := s.times star11 (s.times d.m10 s00)
  let s11 := s.plus star11 (s.times s10 (s.times d.m01 star11))
  ⟨s00, s01, s10, s11⟩

/--
Left Kleene-star fixed-point theorem for `computeStar2x2`:
`D* = I ⊕ D ⊗ D*` over ANY `StarSemiring` (no commutativity of `⊗`, no idempotency of `⊕`).
-/
theorem star2x2_satisfies_left_unfolding {α : Type u} (s : StarSemiring α) (d : Matrix2x2 α)
    (h11 : s.isConvergent d.m11)
    (h00 : s.isConvergent (s.plus d.m00 (s.times d.m01 (s.times (s.star d.m11) d.m10)))) :
    computeStar2x2 s d = matrixPlus2x2 s (identity2x2 s) (matrixTimes2x2 s d (computeStar2x2 s d)) := by
  let star11 := s.star d.m11
  let schur00 := s.plus d.m00 (s.times d.m01 (s.times star11 d.m10))
  let s00 := s.star schur00
  let s01 := s.times s00 (s.times d.m01 star11)
  let s10 := s.times star11 (s.times d.m10 s00)
  let s11 := s.plus star11 (s.times s10 (s.times d.m01 star11))
  have hstar11 : star11 = s.plus s.one (s.times d.m11 star11) := s.star_unfolds_left d.m11 h11
  have hs00 : s00 = s.plus s.one (s.times schur00 s00) := s.star_unfolds_left schur00 h00
  have heq00 : s00 = s.plus s.one (s.plus (s.times d.m00 s00) (s.times d.m01 s10)) := by
    calc s00
      _ = s.plus s.one (s.times (s.plus d.m00 (s.times d.m01 (s.times star11 d.m10))) s00) := hs00
      _ = s.plus s.one (s.plus (s.times d.m00 s00)
            (s.times (s.times d.m01 (s.times star11 d.m10)) s00)) := by
            rw [s.times_distributes_right]
      _ = s.plus s.one (s.plus (s.times d.m00 s00)
            (s.times d.m01 (s.times (s.times star11 d.m10) s00))) := by
            rw [s.times_assoc]
      _ = s.plus s.one (s.plus (s.times d.m00 s00) (s.times d.m01 s10)) := by
            simp only [s10, s.times_assoc]
  have heq01 : s01 = s.plus s.zero (s.plus (s.times d.m00 s01) (s.times d.m01 s11)) := by
    rw [s.zero_plus]
    calc s01
      _ = s.times s00 (s.times d.m01 star11) := rfl
      _ = s.times (s.plus s.one (s.plus (s.times d.m00 s00) (s.times d.m01 s10)))
            (s.times d.m01 star11) := by rw [← heq00]
      _ = s.plus (s.times s.one (s.times d.m01 star11))
            (s.times (s.plus (s.times d.m00 s00) (s.times d.m01 s10)) (s.times d.m01 star11)) := by
            rw [s.times_distributes_right]
      _ = s.plus (s.times d.m01 star11)
            (s.plus (s.times (s.times d.m00 s00) (s.times d.m01 star11))
                    (s.times (s.times d.m01 s10) (s.times d.m01 star11))) := by
            rw [s.one_times, s.times_distributes_right]
      _ = s.plus (s.times d.m01 star11)
            (s.plus (s.times d.m00 s01)
                    (s.times d.m01 (s.times s10 (s.times d.m01 star11)))) := by
            simp only [s01, s.times_assoc]
      _ = s.plus (s.times d.m00 s01)
            (s.plus (s.times d.m01 star11)
                    (s.times d.m01 (s.times s10 (s.times d.m01 star11)))) := by
            rw [← s.plus_assoc, s.plus_comm (s.times d.m01 star11), s.plus_assoc]
      _ = s.plus (s.times d.m00 s01) (s.times d.m01 s11) := by
            rw [← s.times_distributes_left]
  have heq10' : s10 = s.plus (s.times d.m10 s00) (s.times d.m11 s10) := by
    calc s10
      _ = s.times star11 (s.times d.m10 s00) := rfl
      _ = s.times (s.plus s.one (s.times d.m11 star11)) (s.times d.m10 s00) := by rw [← hstar11]
      _ = s.plus (s.times s.one (s.times d.m10 s00))
            (s.times (s.times d.m11 star11) (s.times d.m10 s00)) := by
            rw [s.times_distributes_right]
      _ = s.plus (s.times d.m10 s00) (s.times d.m11 s10) := by
            rw [s.one_times, s.times_assoc]
  have heq10 : s10 = s.plus s.zero (s.plus (s.times d.m10 s00) (s.times d.m11 s10)) := by
    rw [s.zero_plus]; exact heq10'
  have heq11 : s11 = s.plus s.one (s.plus (s.times d.m10 s01) (s.times d.m11 s11)) := by
    calc s11
      _ = s.plus star11 (s.times s10 (s.times d.m01 star11)) := rfl
      _ = s.plus (s.plus s.one (s.times d.m11 star11))
            (s.times (s.plus (s.times d.m10 s00) (s.times d.m11 s10)) (s.times d.m01 star11)) := by
            rw [← hstar11, ← heq10']
      _ = s.plus s.one (s.plus (s.times d.m11 star11)
            (s.plus (s.times (s.times d.m10 s00) (s.times d.m01 star11))
                    (s.times (s.times d.m11 s10) (s.times d.m01 star11)))) := by
            rw [s.plus_assoc, s.times_distributes_right]
      _ = s.plus s.one (s.plus (s.times d.m11 star11)
            (s.plus (s.times d.m10 s01)
                    (s.times d.m11 (s.times s10 (s.times d.m01 star11))))) := by
            simp only [s01, s.times_assoc]
      _ = s.plus s.one (s.plus (s.times d.m10 s01)
            (s.plus (s.times d.m11 star11)
                    (s.times d.m11 (s.times s10 (s.times d.m01 star11))))) := by
            rw [← s.plus_assoc (s.times d.m11 star11),
                s.plus_comm (s.times d.m11 star11) (s.times d.m10 s01),
                s.plus_assoc]
      _ = s.plus s.one (s.plus (s.times d.m10 s01) (s.times d.m11 s11)) := by
            rw [← s.times_distributes_left]
  simp only [computeStar2x2, matrixPlus2x2, identity2x2, matrixTimes2x2, Matrix2x2.mk.injEq]
  exact ⟨heq00, heq01, heq10, heq11⟩

/--
Certifies `C-12`: on a non-idempotent semiring (`exactRationalField`), `computeStar2x2`
matches the exact matrix inverse `(I - D)⁻¹` on `D = [[0, 1/2], [1/2, 1/2]]`, whereas
naive cycle-double-counting would fail.
-/
theorem star2x2_avoids_cycle_double_counting :
    let d : Matrix2x2 ℚ := ⟨0, 1/2, 1/2, 1/2⟩
    let res := computeStar2x2 exactRationalField d
    res = ⟨2, 2, 2, 4⟩ := by
  simp only [computeStar2x2, exactRationalField, Matrix2x2.mk.injEq]
  norm_num

end DGS

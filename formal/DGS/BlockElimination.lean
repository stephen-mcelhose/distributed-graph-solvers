/-
Certifies:
  - `go/reducer/working_matrix.go` (`eliminateSemiringPivotPairInPlace`, `eliminateSemiringScalarPivotInPlace`)
  - `src/dgs/solvers/sql_schur.py` and `src/dgs/solvers/sql_semiring.py` (`C-03` odd tail step)

Proves that eliminating two internal nodes `(p0, p1)` in one 2×2 block step via `computeStar2x2`
produces the EXACT same matrix entries as eliminating `p1` first via a 1×1 scalar step and then
eliminating `p0` via a second 1×1 scalar step — over ANY `StarSemiring` (no commutativity or
idempotency assumed).
-/
import DGS.StarSemiring
import DGS.BlockStar2x2

namespace DGS

/--
Single-node 1×1 Kleene-star elimination update for entry `(i, j)` when eliminating pivot `p`:
  `M'[i, j] = M[i, j] ⊕ M[i, p] ⊗ M[p, p]* ⊗ M[p, j]`
Matches `eliminateSemiringScalarPivotInPlace` in `go/reducer/working_matrix.go`.
-/
def eliminateOneNode {α : Type u} {ι : Type v} (s : StarSemiring α)
    (M : ι → ι → α) (p : ι) : ι → ι → α :=
  fun i j => s.plus (M i j) (s.times (M i p) (s.times (s.star (M p p)) (M p j)))

/--
Two-node 2×2 block Kleene-star elimination update for entry `(i, j)` when eliminating pivot
pair `(p0, p1)` simultaneously using `computeStar2x2`:
  `M'[i, j] = M[i, j] ⊕ [M[i, p0], M[i, p1]] ⊗ D* ⊗ [M[p0, j], M[p1, j]]^T`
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

/--
Core Block Elimination Equivalence Theorem:
Eliminating a 2×2 pivot pair `(p0, p1)` via `computeStar2x2` produces the EXACT same
remaining matrix entries as eliminating `p1` first via `eliminateOneNode` and then
eliminating `p0` via `eliminateOneNode`.

This certifies that our 2×2 block elimination kernel and 1×1 odd-tail kernel (`C-03`)
are algebraically identical over every `StarSemiring`.
-/
theorem eliminateTwoNodes_equals_two_single_steps {α : Type u} {ι : Type v}
    (s : StarSemiring α) (M : ι → ι → α) (p0 p1 i j : ι) :
    eliminateTwoNodes s M p0 p1 i j =
      eliminateOneNode s (eliminateOneNode s M p1) p0 i j := by
  simp only [eliminateTwoNodes, eliminateOneNode, computeStar2x2]
  set star11 := s.star (M p1 p1)
  set schur00 := s.plus (M p0 p0) (s.times (M p0 p1) (s.times star11 (M p1 p0)))
  set s00 := s.star schur00
  set b0 := M i p0
  set b1 := M i p1
  set c0 := M p0 j
  set c1 := M p1 j
  set d01 := M p0 p1
  set d10 := M p1 p0
  -- Expand both sides into the 5 elementary path terms:
  --   T1 = b1 ⊗ star11 ⊗ c1
  --   T2 = b0 ⊗ s00 ⊗ c0
  --   T3 = b0 ⊗ s00 ⊗ d01 ⊗ star11 ⊗ c1
  --   T4 = b1 ⊗ star11 ⊗ d10 ⊗ s00 ⊗ c0
  --   T5 = b1 ⊗ star11 ⊗ d10 ⊗ s00 ⊗ d01 ⊗ star11 ⊗ c1
  set T1 := s.times b1 (s.times star11 c1)
  set T2 := s.times b0 (s.times s00 c0)
  set T3 := s.times b0 (s.times s00 (s.times d01 (s.times star11 c1)))
  set T4 := s.times b1 (s.times star11 (s.times d10 (s.times s00 c0)))
  set T5 := s.times b1 (s.times star11 (s.times d10 (s.times s00 (s.times d01 (s.times star11 c1)))))
  have hLHS :
      s.plus (M i j)
        (s.plus
          (s.times (s.plus (s.times b0 s00) (s.times b1 (s.times star11 (s.times d10 s00)))) c0)
          (s.times
            (s.plus (s.times b0 (s.times s00 (s.times d01 star11)))
              (s.times b1
                (s.plus star11
                  (s.times (s.times star11 (s.times d10 s00)) (s.times d01 star11)))))
            c1)) =
      s.plus (M i j) (s.plus (s.plus T2 T4) (s.plus T3 (s.plus T1 T5))) := by
    simp only [s.times_distributes_right, s.times_distributes_left, s.times_assoc,
               T1, T2, T3, T4, T5]
  have hRHS :
      s.plus (s.plus (M i j) (s.times b1 (s.times star11 c1)))
        (s.times (s.plus b0 (s.times b1 (s.times star11 d10)))
          (s.times s00 (s.plus c0 (s.times d01 (s.times star11 c1))))) =
      s.plus (M i j) (s.plus T1 (s.plus T2 (s.plus T4 (s.plus T3 T5)))) := by
    simp only [s.times_distributes_left, s.times_distributes_right, s.times_assoc,
               s.plus_assoc, T1, T2, T3, T4, T5]
  rw [hLHS, hRHS]
  -- Both sides are `M i j ⊕ (T1 ⊕ T2 ⊕ T4 ⊕ T3 ⊕ T5)` up to associativity & commutativity of `plus`.
  apply congrArg (s.plus (M i j))
  calc s.plus (s.plus T2 T4) (s.plus T3 (s.plus T1 T5))
    _ = s.plus (s.plus T2 T4) (s.plus T1 (s.plus T3 T5)) := by
          rw [← s.plus_assoc T3 T1 T5, s.plus_comm T3 T1, s.plus_assoc T1 T3 T5]
    _ = s.plus T1 (s.plus (s.plus T2 T4) (s.plus T3 T5)) := by
          rw [← s.plus_assoc (s.plus T2 T4) T1, s.plus_comm (s.plus T2 T4) T1, s.plus_assoc]
    _ = s.plus T1 (s.plus T2 (s.plus T4 (s.plus T3 T5))) := by
          rw [s.plus_assoc T2 T4]

end DGS

/-
Certifies:
  - `go/reducer/compose.go` (`SemiringReductionResultToEdges`, `MergeSemiringReductions`)
  - `go/reducer/hierarchical_test.go` (Issue #31 2-level hierarchical breakout)

Proves:
  1. `zero_edge_filtering_preserves_operator`: skipping `s.zero` entries when lifting a
     reduced boundary operator back into sparse edges leaves the reconstructed matrix identical.
  2. `level1_eliminates_separated_internal_without_bus`: when regional border node `x_border`
     separates internal node `y_internal` from bus nodes `(i, j)` (`M i y_internal = 0` and
     `M y_internal j = 0`), Level 1 reduces `y_internal` onto `x_border` WITHOUT seeing any
     bus edges, lifts ONLY the reduced border self-loop onto the Level 2 bus graph, and Level 2
     eliminates `x_border` — matching monolithic `eliminateTwoNodes` identically.
  3. `dropping_self_loops_breaks_equivalence_counterexample`: on a real 3-node graph (`Fin 3`:
     `bus=0`, `border=1`, `internal=2`), calling `eliminateOneNode` in Level 1 induces a `1/2`
     self-loop on `border`; keeping it gives `2`, while dropping it gives `1 ≠ 2`.
-/
import DGS.StarSemiring
import DGS.SemiringCatalog
import DGS.BlockElimination
import Mathlib.Tactic.NormNum

universe u v

namespace DGS

/--
Certifies `go/reducer/compose.go:SemiringReductionResultToEdges`:
Filtering out entries equal to `s.zero` when lifting a reduced boundary matrix to sparse edges
and reconstructing by starting from `s.zero` and accumulating kept entries preserves every cell.
-/
theorem zero_edge_filtering_preserves_operator {α : Type u} [DecidableEq α]
    (s : StarSemiring α) (val : α) :
    (if val = s.zero then s.zero else s.plus s.zero val) = val := by
  split_ifs with h
  · exact h.symm
  · exact s.zero_plus val

/--
Level 1 regional reduction (`go/reducer/compose.go` + `hierarchical_test.go`):
Eliminates internal node `y_internal` onto regional border node `x_border` using ONLY
entries inside the region (`(x_border, x_border)`, `(x_border, y_internal)`,
`(y_internal, y_internal)`, `(y_internal, x_border)`), with zero access to global bus nodes.
-/
def level1BorderEntry {α : Type u} {ι : Type v} (s : StarSemiring α)
    (M : ι → ι → α) (x_border y_internal : ι) : α :=
  s.plus (M x_border x_border)
    (s.times (M x_border y_internal)
      (s.times (s.star (M y_internal y_internal)) (M y_internal x_border)))

/--
Lifts the Level 1 regional reduction onto the Level 2 bus+border graph by replacing ONLY the
`(x_border, x_border)` entry with `level1BorderEntry`, leaving all bus edges untouched.
-/
def liftRegionalBorderToLevel2 {α : Type u} {ι : Type v} [DecidableEq ι]
    (s : StarSemiring α) (M : ι → ι → α) (x_border y_internal : ι) : ι → ι → α :=
  fun a b =>
    if a = x_border ∧ b = x_border then level1BorderEntry s M x_border y_internal
    else M a b

/--
Classical math: **Separator-Aware Crabtree–Haynsworth Quotient Property**
(Multi-Level Nested Dissection / Hierarchical Schur Reduction: `M / (D₁ ∪ D₂) = (M / D₁) / D₂'`).
Certifies true separator-aware 2-level hierarchical elimination (`go/reducer/compose.go`, Issue #31):
When regional border node `x_border` separates internal node `y_internal` from global bus nodes
`i` and `j` (`M i y_internal = s.zero` and `M y_internal j = s.zero`, with `i ≠ x_border` and
`j ≠ x_border`):
  - Level 1 runs locally on `(x_border, y_internal)` via `level1BorderEntry` (no bus access),
  - `liftRegionalBorderToLevel2` merges that reduced border operator onto the bus graph,
  - Level 2 eliminates `x_border` onto `(i, j)` via `eliminateOneNode`,
yielding the exact same result as monolithic 2-node elimination `eliminateTwoNodes`.
-/
theorem level1_eliminates_separated_internal_without_bus {α : Type u} {ι : Type v} [DecidableEq ι]
    (s : StarSemiring α) (M : ι → ι → α) (x_border y_internal i j : ι)
    (hi : i ≠ x_border) (hj : j ≠ x_border)
    (hBusToInternal : M i y_internal = s.zero)
    (hInternalToBus : M y_internal j = s.zero) :
    eliminateOneNode s (liftRegionalBorderToLevel2 s M x_border y_internal) x_border i j =
      eliminateTwoNodes s M x_border y_internal i j := by
  rw [eliminate_two_nodes_equals_two_single_steps s M x_border y_internal i j]
  simp only [eliminateOneNode, liftRegionalBorderToLevel2, level1BorderEntry,
             hi, hj, false_and, and_false, and_self, ↓reduceIte,
             hBusToInternal, hInternalToBus,
             s.zero_times, s.times_zero, s.plus_zero]

/--
Certifies the non-negotiable self-loop invariant in `go/reducer/compose.go`:
Constructs a real 3-node graph (`Fin 3`: `bus = 0`, `border = 1`, `internal = 2`) where:
  - `bus ↔ border` has weight `1`,
  - `border → internal` has weight `1/2`, `internal → border` has weight `1`.
Eliminating `internal = 2` via `eliminateOneNode` induces a `1/2` self-loop on `border = 1`.
Eliminating `border = 1` with that self-loop preserved gives `bus → bus = 2`, whereas
zeroing `(1, 1)` during lifting gives `1 ≠ 2`.
-/
theorem dropping_self_loops_breaks_equivalence_counterexample :
    let M : Fin 3 → Fin 3 → ℚ := fun a b =>
      match a.val, b.val with
      | 0, 1 => 1
      | 1, 0 => 1
      | 1, 2 => 1 / 2
      | 2, 1 => 1
      | _, _ => 0
    let M_L1 := eliminateOneNode exactRationalField M 2
    let M_L1_dropped : Fin 3 → Fin 3 → ℚ := fun a b =>
      if a = 1 ∧ b = 1 then 0 else M_L1 a b
    let kept := eliminateOneNode exactRationalField M_L1 1 0 0
    let dropped := eliminateOneNode exactRationalField M_L1_dropped 1 0 0
    M_L1 1 1 = 1 / 2 ∧ kept = 2 ∧ dropped = 1 ∧ kept ≠ dropped := by
  simp only [eliminateOneNode, exactRationalField]
  norm_num

end DGS

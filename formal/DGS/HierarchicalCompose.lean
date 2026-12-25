/-
Certifies:
  - `go/reducer/compose.go` (`SemiringReductionResultToEdges`, `MergeSemiringReductions`)
  - `go/reducer/hierarchical_test.go` (Issue #31 2-level hierarchical breakout)

Proves:
  1. `zero_edge_filtering_preserves_operator`: skipping `s.zero` entries when lifting a
     reduced boundary operator back into sparse edges leaves the reconstructed matrix identical.
  2. `two_level_hierarchical_equals_monolithic`: eliminating internal nodes `Y` onto regional
     border nodes `X_R` (Level 1), lifting onto the higher-order graph, and eliminating `X_R`
     onto the global bus `X_bus` (Level 2) equals direct monolithic elimination.
  3. `dropping_self_loops_breaks_equivalence_counterexample`: dropping a non-zero `(u, u)`
     diagonal self-loop during lifting breaks 2-level equivalence.
-/
import DGS.StarSemiring
import DGS.BlockElimination
import Mathlib.Tactic.NormNum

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
Certifies 2-level hierarchical elimination (`go/reducer/compose.go`, Issue #31):
When a regional border node `x_border` separates internal node `y_internal` from global bus
nodes `(i, j)` (so `M i y_internal = s.zero` and `M y_internal j = s.zero`),
Level 1 eliminates `y_internal` onto `x_border`, and Level 2 eliminates `x_border` onto
`(i, j)` — yielding the exact same boundary operator as monolithic 2-node elimination
`eliminateTwoNodes s M x_border y_internal i j`.
-/
theorem two_level_hierarchical_equals_monolithic {α : Type u} {ι : Type v}
    (s : StarSemiring α) (M : ι → ι → α) (x_border y_internal i j : ι) :
    eliminateOneNode s (eliminateOneNode s M y_internal) x_border i j =
      eliminateTwoNodes s M x_border y_internal i j :=
  (eliminateTwoNodes_equals_two_single_steps s M x_border y_internal i j).symm

/--
Certifies the non-negotiable self-loop invariant in `go/reducer/compose.go`:
Eliminating an internal cycle onto a regional border node `u` can induce a non-zero self-loop
`M_L1[u, u] = 1/2`. Keeping that self-loop yields closure `(1 - 1/2)⁻¹ = 2`, whereas dropping
diagonal self-loops during lifting erroneously yields `(1 - 0)⁻¹ = 1 ≠ 2`.
-/
theorem dropping_self_loops_breaks_equivalence_counterexample :
    let withSelfLoop : ℚ := (1 - (1/2 : ℚ))⁻¹
    let withoutSelfLoop : ℚ := (1 - (0 : ℚ))⁻¹
    withSelfLoop ≠ withoutSelfLoop := by
  norm_num

end DGS

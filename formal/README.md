# `formal/` — Lean 4 Formal Algebraic Verification Companion

Compile-time mathematical proof companion for `distributed-graph-solvers` (Issue #35). Lean 4 is **not** a runtime dependency of the Go or Python libraries; it formally proves the exact algebraic contracts that guarantee our Go, Python, and SQL elimination algorithms are sound.

## Quickstart

Requires [`elan`](https://github.com/leanprover/elan) (Lean 4 version manager). The exact toolchain is pinned in [`lean-toolchain`](lean-toolchain).

```bash
make lean-install    # install elan, pinned Lean 4 toolchain, and prebuilt Mathlib cache (~5-7 GiB)
make verify-formal   # build proofs + dgs-oracle, check math-toolbox sync, and run Go rapid differential tests
```

## Module Map (Programmer-Friendly Trust Surface)

| Lean Module | Go / Python / SQL Surface Certified | What It Proves |
| :--- | :--- | :--- |
| [`DGS/StarSemiring.lean`](DGS/StarSemiring.lean) | `go/semiring/semiring.go`, `go/reducer/guards.go` | `StarSemiring` contract with explicit `isConvergent` guard predicate and left/right Kleene-star unfolding |
| [`DGS/SemiringCatalog.lean`](DGS/SemiringCatalog.lean) | `go/semiring/{boolean,field,tropical,bottleneck,product,lexicographic}.go` | Valid `StarSemiring` instances + proof of why `Bottleneck` cannot be the first component of `Lexicographic` |
| [`DGS/BlockStar2x2.lean`](DGS/BlockStar2x2.lean) | `go/semiring/schur.go` (`Star2x2`), `src/dgs/solvers/sql_semiring.py`, `T-04`, `C-12` | Left & right 2×2 Kleene-star unfolding without assuming idempotent $\oplus$ or commutative $\otimes$; cycle double-counting avoidance |
| [`DGS/BlockElimination.lean`](DGS/BlockElimination.lean) | `go/reducer/working_matrix.go`, `src/dgs/solvers/sql_schur.py`, `C-03` | 2×2 block elimination via `computeStar2x2` equals two sequential 1×1 eliminations; odd-tail compatibility |
| [`DGS/FundamentalForm.lean`](DGS/FundamentalForm.lean) | `go/reducer/reducer.go`, `go/graph/laplacian.go`, `go/domain/kron`, `T-02`, `T-03` | `(I - M)` shift recovers stochastic complement; Kron preserves zero row sums; Markov preserves row sums = 1; survival conditioning |
| [`DGS/ScatterGather.lean`](DGS/ScatterGather.lean) | `go/reducer/semiring_scatter.go`, `AuditSubdomainBoundaries`, `C-08` | Disjoint scatter-gather equals monolithic elimination over any `Semiring`; backdoor-edge counterexample |
| [`DGS/HierarchicalCompose.lean`](DGS/HierarchicalCompose.lean) | `go/reducer/compose.go`, `hierarchical_test.go`, Issue #31 | Zero-edge filtering invariance, 2-level hierarchical equals monolithic elimination, self-loop preservation counterexample |
| [`DGS/Oracle.lean`](DGS/Oracle.lean) (`dgs-oracle`) | `go/reducer/lean_oracle_test.go`, `Makefile` (`verify-formal`) | Executable exact rational/tropical/boolean JSON oracle differential-tested against Go via `rapid` |

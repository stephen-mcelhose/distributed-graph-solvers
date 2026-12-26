# `formal/` — Lean 4 Formal Algebraic Verification Companion

Compile-time mathematical proof companion for `distributed-graph-solvers` (Issue #35). Lean 4 is **not** a runtime dependency of the Go or Python libraries; it formally proves the exact algebraic contracts that guarantee our Go, Python, and SQL elimination algorithms are sound, and ships an exact rational/tropical/boolean oracle (`dgs-oracle`) differential-tested against Go via `rapid`.

## Quickstart

Requires [`elan`](https://github.com/leanprover/elan) (Lean 4 version manager). The exact toolchain is pinned in [`lean-toolchain`](lean-toolchain) with `autoImplicit = false` in [`lakefile.toml`](lakefile.toml).

```bash
make lean-install    # install elan, pinned Lean 4 toolchain, and prebuilt Mathlib cache (~5-7 GiB)
make verify-formal   # build proofs + dgs-oracle, check math-toolbox sync, and run Go rapid differential tests
```

## Module Map (Programmer-Friendly Trust Surface)

| Lean Module | Classical Math Name | Go / Python / SQL Surface Certified | What It Proves |
| :--- | :--- | :--- | :--- |
| [`DGS/StarSemiring.lean`](DGS/StarSemiring.lean) | **Closed / Star-Semiring & Conway Semiring** (Lehmann 1977; Conway 1971) | [`go/semiring/semiring.go`](../go/semiring/semiring.go), [`go/reducer/guards.go`](../go/reducer/guards.go) | `StarSemiring` contract with explicit `isConvergent` guard, `ConwayStarSemiring` (`star_sum`, `star_product`), and `StarSemiring.toMathlibSemiring` bridge |
| [`DGS/SemiringCatalog.lean`](DGS/SemiringCatalog.lean) | **Tropical, Bottleneck, Probability, Eisner Expectation (Dual Numbers), Bounded Distributive Lattice (Prime-Factorization), Product & Lexicographic Rigs** | [`go/semiring/`](../go/semiring/README.md) (`boolean`, `field`, `tropical`, `bottleneck`, `maxproduct`, `sumproduct`, `expectation`, `divisibility`, `product`, `lexicographic`) | 11 concrete `StarSemiring`/`ConwayStarSemiring` instances (`booleanReachability`/`booleanConway`, `exactRationalField`, `tropicalMinPlus`, `tropicalMaxPlus`, `bottleneckCapacity`, `maxProduct`, `sumProduct`, `lexicographicMinPlus`, `expectationSemiring`, `divisibilityConway`, `dualDivisibilityConway`) + 1 combinator (`productSemiring`) + proof that `Lexicographic[Bottleneck, TropicalMinPlus]` violates left-distributivity |
| [`DGS/BlockStar2x2.lean`](DGS/BlockStar2x2.lean) | **Lehmann–Conway 2×2 Block Kleene-Star Closure** | [`go/semiring/schur.go`](../go/semiring/schur.go) (`Star2x2`), [`src/dgs/solvers/sql_semiring.py`](../src/dgs/solvers/sql_semiring.py), [`T-04`](../docs/math-toolbox.md), [`C-12`](../docs/falsifiable-claims.md) | Both left (`D* = I ⊕ D ⊗ D*`) and right (`D* = I ⊕ D* ⊗ D`) 2×2 Kleene-star unfolding without idempotent `⊕` or commutative `⊗`, decomposed into 4 per-entry lemmas each + strictly convergent cycle double-counting counterexample |
| [`DGS/BlockElimination.lean`](DGS/BlockElimination.lean) | **Crabtree–Haynsworth Quotient Property (1969) & Elimination-Order Invariance** | [`go/reducer/working_matrix.go`](../go/reducer/working_matrix.go), [`src/dgs/solvers/sql_schur.py`](../src/dgs/solvers/sql_schur.py), [`C-03`](../docs/falsifiable-claims.md) | `eliminate_two_nodes_equals_two_single_steps` (2×2 block step = two 1×1 steps via 5 named walk families) and `eliminate_one_node_is_order_invariant` over `ConwayStarSemiring` |
| [`DGS/FundamentalForm.lean`](DGS/FundamentalForm.lean) | **Meyer Stochastic Complement, Kron Reduction, Neumann Series, Banachiewicz–Schur & Kemeny–Snell Sojourn** | [`go/reducer/leaves.go`](../go/reducer/leaves.go#L138-L164), [`go/reducer/reducer.go`](../go/reducer/reducer.go), [`go/domain/kron`](../go/domain/kron/README.md), [`go/domain/factor`](../go/domain/factor/README.md), [`ExpectedInteriorSojourn`](../go/measurement/semiring_builder.go#L162) | Scale-invariant Frobenius conditioning (`T-01`), Fundamental Form recovery + DAG nilpotent inverse + stochastic complement (`T-02`), survival conditioning in `[0, 1]` (`T-03`), Kron zero row sums, Gaussian precision-block Schur inverse (`T-07`), and unique non-negative expected sojourn (`T-10`) |
| [`DGS/ScatterGather.lean`](DGS/ScatterGather.lean) | **Block-Diagonal Closure/Inverse Separability & Schur Additivity** | [`go/reducer/semiring_scatter.go`](../go/reducer/semiring_scatter.go), [`AuditSubdomainBoundaries`](../go/reducer/reducer.go#L63), [`C-08`](../docs/falsifiable-claims.md) | Derives block-diagonal closure & inverse from zero backdoor edges (`block_diagonal_star_unfolds`, `block_diagonal_inv`), proves scatter-gather equals monolithic elimination over any `DGS.StarSemiring`, and proves concrete 2×2 backdoor divergence |
| [`DGS/HierarchicalCompose.lean`](DGS/HierarchicalCompose.lean) | **Separator-Aware Quotient Property (Nested Dissection / Hierarchical Schur)** | [`go/reducer/compose.go`](../go/reducer/compose.go), [`go/reducer/hierarchical_test.go`](../go/reducer/hierarchical_test.go), Issue #31 | Zero-edge filtering invariance, separator-aware 2-level hierarchical equivalence (`level1_eliminates_separated_internal_without_bus`), and real 3-node self-loop preservation counterexample |
| [`DGS/Oracle.lean`](DGS/Oracle.lean) (`dgs-oracle`) | **Exact Rational/Boolean Differential Oracle** | [`go/reducer/lean_oracle_test.go`](../go/reducer/lean_oracle_test.go), [`Makefile`](../Makefile) (`verify-formal`) | Guarded `O(k · n²)` exact JSON oracle covering 4 modes (`tropical_min_plus`, `boolean`, `markov_absorbing`, `equilibrium_linear_schur`) differential-tested against Go via `rapid` |

## What Is Formally Verified vs. Empirically Tested

| Property | Where Verified | Notes / Boundary |
| :--- | :--- | :--- |
| Scalar semiring axioms (`Boolean`, `LinearField`, `TropicalMinPlus`, `TropicalMaxPlus`, `Bottleneck`, `MaxProduct`, `SumProduct`, `Expectation`, `Divisibility`, `DualDivisibility`, `Product`, `Lexicographic[MinPlus, MinPlus]`) | Lean 4 (`SemiringCatalog.lean`) | Exact over `ℚ` / `ℕ` / `Bool` / explicit `inductive` types (zero floating-point rounding) |
| `Regexp` & `Provenance` string semirings | Go `rapid` + [`C-15`](../docs/falsifiable-claims.md) | `Regexp` is a `ConwayStarSemiring` modulo regular-language equivalence; `Provenance` with `Star("1")="1"` is a `StarSemiring` only under idempotent/absorptive provenance (acyclic semiring for non-idempotent `ℕ[X]`) |
| `Log` semiring (`log-sum-exp`) | Go `rapid` + [`T-09`](../docs/math-toolbox.md) | Transcendental `exp`/`log` isomorphism to `SumProduct` (`ℝ≥0`); tested numerically for underflow |
| 2×2 block Kleene star & elimination-order invariance | Lean 4 (`BlockStar2x2.lean`, `BlockElimination.lean`) | Order invariance requires `ConwayStarSemiring` (`star_sum`, `star_product`) |
| `StateReducer` IEEE-754 rounding, `kappa_F` threshold, SQLite `TEMP` tables | Go `rapid` + Python/SQL `pytest` + `dgs-oracle` differential tests | Lean verifies exact algebra; `lean_oracle_test.go` bridges Lean exact `ℚ` to Go `float64` within `1e-9` |

## Lean 4 for Go & Python Engineers (Cheat Sheet)

If you read Go or Python daily and are opening `.lean` files for the first time:

| Lean Syntax | Go / Python Mental Model | Why It Appears Here |
| :--- | :--- | :--- |
| `structure StarSemiring (α : Type u)` | Generic `interface` / `struct` (`Semiring[T]`) plus law proofs | Bundles operations and proof obligations together |
| `inductive TropicalMinPlusValue \| posInf \| finite (val : ℚ)` | Tagged union / algebraic enum (`+Inf` vs finite rational) | Avoids floating-point `NaN`/`Inf` ambiguity in exact proofs |
| `[Fintype k] [DecidableEq k]` | Finite index set `0..k-1` with `==` comparison | Required by Mathlib `Matrix` sums (`∑ i, ...`) and identity `1` |
| `Sum k1 k2` | Tagged union of subdomain `Y1` indices and subdomain `Y2` indices | Used in `ScatterGather.lean` instead of `k1 ⊕ k2` to avoid confusion with semiring `⊕` |
| `A *ᵥ v` | Matrix-vector multiplication (`A @ v` in NumPy) | Used in Kron (`L *ᵥ 1 = 0`), Markov (`P *ᵥ 1 = 1`), and Sojourn (`(I - P_YY) *ᵥ t = s`) |
| `ℚ` division (`0⁻¹ = 0`) | Total function in Mathlib (no panic on divide-by-zero) | Why `isConvergent` in `StarSemiring.lean` and explicit `1 - a == 0` guards in `Oracle.lean` are mandatory! |
| `rw [h]` / `simp only [...]` | Substitute equation `h` / apply targeted algebraic rewrite rules | Steps inside `calc` chains read top-to-bottom like textbook algebra |
| `ring` / `abel` / `linarith` / `field_simp` / `norm_num` | Automated decision procedures for polynomials, addition, linear inequalities, fractions, and concrete rational arithmetic | Discharges routine algebra without hand-written boilerplate |

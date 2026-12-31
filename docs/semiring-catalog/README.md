# Semiring Catalog (RFD Reference Cards)

Canonical per-rig specifications for every semiring and combinator in [`go/semiring/`](../../go/semiring/). Each card follows the [`feature_math_or_solver.md`](../../.github/ISSUE_TEMPLATE/feature_math_or_solver.md) contract (Plain-English Goal, Algebraic Contract, Known Numerical Hazards, Verified Primary References, Lean 4 Proof, and Guard).

Enforced 1:1 with `go/semiring/*.go` (plus path, domain-solver, guard, and DOI checks) by [`scripts/check_semiring_catalog.py`](../../scripts/check_semiring_catalog.py) (`make catalog-check` / `make catalog-links`).

| Rig / Combinator | Carrier (`T`) | Guard | Lean 4 Proof | Card |
| :--- | :--- | :--- | :--- | :--- |
| `Boolean` | `bool` | None *(total)* | `booleanConway` (`ConwayStarSemiring`) | [`boolean.md`](boolean.md) |
| `Bottleneck` | `float64` | None *(total, `NaN` rejected)* | `bottleneckCapacity` (`StarSemiring`) | [`bottleneck.md`](bottleneck.md) |
| `Divisibility` / `DualDivisibility` | `uint64` | `DivisibilityGuard` / `DualDivisibilityGuard` | `divisibilityConway` / `dualDivisibilityConway` | [`divisibility.md`](divisibility.md) |
| `Dual[T]` / `VectorDual4[T]` | `DualValue[T]` / `VectorDual4Value[T]` | `Dual*Guard` / `VectorDual4*Guard` | `dualStarSemiring` / `dualConway` | [`dual.md`](dual.md) |
| `Expectation` | `ExpectationValue` | `ExpectationGuard` | `expectationSemiring` (`StarSemiring`) | [`expectation.md`](expectation.md) |
| `LinearField` | `float64` | `LinearFieldGuard` | `exactRationalField` (`StarSemiring`) | [`field.md`](field.md) |
| `Lexicographic[A, B]` | `Tuple[A, B]` | `LexicographicGuard` | `lexicographicMinPlus` + counterexample | [`lexicographic.md`](lexicographic.md) |
| `Log` | `float64` | `LogGuard` | *Isomorphic to `SumProduct` over $\mathbb{R}_{\ge 0}$* | [`log.md`](log.md) |
| `MaxProduct` | `float64` | `MaxProductGuard` | `maxProduct` (`StarSemiring`) | [`maxproduct.md`](maxproduct.md) |
| `Product[A, B]` | `Tuple[A, B]` | Component guards | `productSemiring` (`StarSemiring`) | [`product.md`](product.md) |
| `Provenance` | `string` | None *(symbolic)* | *Symbolic expression algebra* | [`provenance.md`](provenance.md) |
| `Regexp` | `string` | None *(symbolic)* | *Kleene language algebra* | [`regexp.md`](regexp.md) |
| `SecondOrderExpectation` | `SecondOrderExpectationValue` | `SecondOrderExpectationGuard` | Nested `dualStarSemiring (dualStarSemiring exactRationalField)` (`T-13`) | [`second_order_expectation.md`](second_order_expectation.md) |
| `ShortLex` | `string` | None *(total, `"∅"` excluded)* | `shortLex` / `shortLexConway` | [`shortlex.md`](shortlex.md) |
| `SumProduct` | `float64` | `SumProductGuard` | `sumProduct` (`StarSemiring`) | [`sumproduct.md`](sumproduct.md) |
| `TropicalMinPlus` / `TropicalMaxPlus` | `float64` | `TropicalMinPlusGuard` / `TropicalMaxPlusGuard` | `tropicalMinPlus` / `tropicalMaxPlus` | [`tropical.md`](tropical.md) |

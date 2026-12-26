# `go/semiring` — Star-Semiring Catalog & Algebraic Metadata

Single source of truth for the algebraic properties, value domains, convergence hazards, and operational routing of all 12 star-semirings implementing [`Semiring[T]`](semiring.go).

---

## 1. Semiring Catalog & Algebraic Metadata

| Semiring | Go Type `T` | Math Domain | `Plus (⊕)` | `Times (⊗)` | `Zero` | `One` | `Star (a*)` | Idempotent `⊕` | Commutative `⊗` | Additive Inverses | Divergence / Cycle Hazard & Guard | Primary Domain / Frontend |
| --- | --- | --- | --- | --- | --- | --- | --- | :---: | :---: | :---: | --- | --- |
| [`TropicalMinPlus`](tropical.go) | `float64` | $\mathbb{R} \cup \{+\infty\}$ | $\min(a,b)$ | $a + b$ | $+\infty$ | `0.0` | `0.0` if $a \ge 0$, else $-\infty$ | Yes | Yes | No | Negative cycles ($a < 0$) → `reducer.TropicalMinPlusGuard()` | Shortest path ([`routing`](../domain/routing)) |
| [`TropicalMaxPlus`](tropical.go) | `float64` | $\mathbb{R} \cup \{-\infty\}$ | $\max(a,b)$ | $a + b$ | $-\infty$ | `0.0` | `0.0` if $a \le 0$, else $+\infty$ | Yes | Yes | No | Positive cycles ($a > 0$) → `reducer.TropicalMaxPlusGuard()` | Critical path / scheduling |
| [`Bottleneck`](bottleneck.go) | `float64` | $\mathbb{R}^+ \cup \{+\infty\}$ | $\max(a,b)$ | $\min(a,b)$ | `0.0` | $+\infty$ | $+\infty$ | Yes | Yes | No | None (weights must be $\ge 0$) | Widest-path capacity ([`routing`](../domain/routing)) |
| [`LinearField`](field.go) | `float64` | $\mathbb{R}$ | $a + b$ | $a \times b$ | `0.0` | `1.0` | $\frac{1}{1-a}$ ($+\infty$ near $1$) | No | Yes | Yes | Singularity / ill-conditioning → `StateReducer` ($\kappa_F$) | Electrical Kron / Laplacian ([`kron`](../domain/kron)) |
| [`MaxProduct`](maxproduct.go) | `float64` | $[0, 1]$ | $\max(a,b)$ | $a \times b$ | `0.0` | `1.0` | `1.0` if $a \le 1$, else $+\infty$ | Yes | Yes | No | Weights $\notin [0,1]$ or 2-cycle $> 1$ → `reducer.MaxProductGuard()` | Viterbi MAP decoding ([`viterbi`](../domain/viterbi)) |
| [`SumProduct`](sumproduct.go) | `float64` | $[0, 1]$ | $a + b$ | $a \times b$ | `0.0` | `1.0` | $\frac{1}{1-a}$ ($+\infty$ if $a \ge 1$) | No | Yes | No | Spectral radius $\rho(D) \ge 1$ → `reducer.SumProductGuard()` | Graphical-model marginals ([`factor`](../domain/factor)) |
| [`Log`](log.go) | `float64` | $\mathbb{R}_{\le 0} \cup \{-\infty\}$ | $\operatorname{logaddexp}(a,b)$ | $a + b$ | $-\infty$ | `0.0` | $-\ln(-\operatorname{expm1}(a))$ ($+\infty$ if $a \ge 0$) | No | Yes | No | Non-negative log-loop ($a \ge 0$) → `reducer.LogGuard()` | Log-space forward marginals ([`viterbi`](../domain/viterbi)) |
| [`Boolean`](boolean.go) | `bool` | $\{\text{false}, \text{true}\}$ | $a \lor b$ | $a \land b$ | `false` | `true` | `true` | Yes | Yes | No | None (always convergent) | Reachability / isolation ([`netkat`](../domain/netkat)) |
| [`Regexp`](regexp.go) | `string` | Formal languages over $\Sigma^*$ | `(a\|b)` | `ab` | `"∅"` | `""` ($\varepsilon$) | `(a)*` (`""` for `"∅"` / `""`) | Yes | **No** | No | None (do not use `"∅"` as a literal label) | Path regex synthesis ([`netkat`](../domain/netkat)) |
| [`Provenance`](provenance.go) | `string` | Symbolic polynomials | `(a + b)` | `(a · b)` | `"0"` | `"1"` | `(a)*` (`"1"` for `"0"` / `"1"`) | No | **No** *(syntactic)* | No | None (do not use `"0"` / `"1"` as literal tokens) | Relational query lineage |
| [`Product[A, B]`](product.go) | `Tuple[A, B]` | $A \times B$ | Component-wise | Component-wise | `(0_A, 0_B)` | `(1_A, 1_B)` | `(a^*, b^*)` | Inherits | Inherits | Inherits | Inherits component hazards | Independent multi-attribute tracing |
| [`Lexicographic[A, B]`](lexicographic.go) | `Tuple[A, B]` | $A \times B$ (`A comparable`) | Atomic winner on `A`, tie-break via `B` | Component-wise (`Zero_A` annihilates) | `(0_A, 0_B)` | `(1_A, 1_B)` | Tie-breaks `A.One()` loops via `B.Star` | Inherits | Inherits | No | `A` **must** be selective & cancellative (`TropicalMinPlus` / `TropicalMaxPlus`, **not** `Bottleneck`) | Coupled cost + hop tie-breaking ([`routing`](../domain/routing)) |

---

## 2. Which Semiring Should I Pick?

- **Minimum latency / shortest distance:** `TropicalMinPlus` + `reducer.TropicalMinPlusGuard()`.
- **Maximum throughput / bottleneck capacity:** `Bottleneck` (no guard needed; enforce weights $\ge 0$ at entry).
- **Lowest cost, tie-broken by fewest hops:** `Lexicographic[TropicalMinPlus, TropicalMinPlus]` (never use `Product` for coupled path tie-breaking, or costs from one path can mix with hop counts from another).
- **Electrical grid / graph Laplacian / Gaussian precision:** `LinearField` via `reducer.StateReducer` (`OperatorFamilyEquilibrium`, which applies `A - B D^-1 C` and scale-invariant $\kappa_F$ conditioning).
- **Markov transition probabilities / DAG path sums:** `StateReducer` (`OperatorFamilyMarkovTransition` / `OperatorFamilyAcyclicPath`, using the `I - M` Fundamental Form shift), or `SumProduct` + `reducer.SumProductGuard()`.
- **Viterbi most-likely path (MAP):** `MaxProduct` + `reducer.MaxProductGuard()` (or `Log` + `reducer.LogGuard()` for long sequences where probabilities underflow).
- **Packet reachability / firewall isolation:** `Boolean`; add `Regexp` when you need the symbolic path expression.
- **Database lineage / derivation tracking:** `Provenance`.

---

## 3. Generic $2 \times 2$ Block Closure (`Star2x2`)

[`Star2x2[T]`](schur.go) computes the exact $2 \times 2$ Kleene star closure $\mathbf{D}^*$ over any closed `Semiring[T]` without assuming commutativity of $\otimes$ or idempotency of $\oplus$:

$$s_{11}^{(0)} = d_{11}^*, \quad s_{00} = (d_{00} \oplus d_{01} s_{11}^{(0)} d_{10})^*, \quad s_{01} = s_{00} d_{01} s_{11}^{(0)}, \quad s_{10} = s_{11}^{(0)} d_{10} s_{00}, \quad s_{11} = s_{11}^{(0)} \oplus s_{10} d_{01} s_{11}^{(0)}$$

See [`docs/math-toolbox.md`](../../docs/math-toolbox.md) (`T-04`, `T-09`) for numerical stability notes and primary references.

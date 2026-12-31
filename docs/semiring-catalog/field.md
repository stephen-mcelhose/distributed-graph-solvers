# `LinearField` — Real-Valued Linear Schur Complement & Kron Reduction

## Plain-English Operational Goal
Performs classical real-valued algebraic elimination over $(\mathbb{R}, +, \times)$ for linear equilibrium systems, electrical resistor/power-grid Kron reduction ($Y_{\text{red}} = Y_{XX} - Y_{XY} Y_{YY}^{-1} Y_{YX}$), and Gaussian precision-matrix marginalization.
- **Domain solvers:** `kron.KronCircuitSolver` (plus `Dual(LinearField)` in `kron.LineSensitivitySolver`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `float64` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `a + b` / `0.0` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `a * b` / `1.0` |
| **`Star` ($a^*$)** | `1 / (1 - a)` when $|1 - a| \ge 10^{-15}$, else `+Inf` |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), non-idempotent |
| **Lean 4 Class** | `StarSemiring ℚ` (`exactRationalField` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | `LinearFieldGuard()`: finite weights, non-singular pivots ($1 - a \neq 0$, conditioned $2\times 2$ blocks). |

## Known Hazards & Numerical Traps
- **Fundamental-Form sign shift:** Standard Schur complement is $S = A - B D^{-1} C$, whereas star-semiring elimination computes $A + B (I - D)^{-1} C$. Callers solving $S = A - B D^{-1} C$ must shift into Fundamental Form ($M = I - L$, negate off-diagonals) and recover after elimination (see `go/domain/kron/sensitivity.go` and `go/reducer/leaves.go`).
- **Floating-point cancellation & singular pivots:** Unlike non-negative rigs (`SumProduct`, `Tropical*`), signed `LinearField` allows destructive cancellation and singular interior submatrices (e.g., floating electrical islands with zero ground admittance).
- **`0 * ±Inf` IEEE-754 annihilation:** Enforced to return `0.0` (never `NaN`) while propagating `NaN` inputs.

## Verified Primary References
- Dörfler & Bullo (2013), *Kron Reduction of Graphs with Applications to Electrical Networks* — https://doi.org/10.1109/TCSI.2012.2215780
- Schur complement — https://en.wikipedia.org/wiki/Schur_complement

## Implementation & Verification
- Go: `go/semiring/field.go`, `go/reducer/guards.go` (`LinearFieldGuard`), `go/domain/kron/`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`exactRationalField`), `formal/DGS/FundamentalForm.lean` (`kron_reduction_preserves_zero_row_sums`) + `dgs-oracle` differential parity

# `Divisibility` & `DualDivisibility` — Discrete Period / Clock Synchronization

## Plain-English Operational Goal
Folds discrete integer periods, polling intervals, or clock dividers across a dependency graph without floating-point rounding:
- **`Divisibility` (`gcd`, `lcm`):** Finds the coarsest common cadence (`gcd` across parallel branches, `lcm` along sequential chains).
- **`DualDivisibility` (`lcm`, `gcd`):** Dual lattice (`lcm` across parallel branches, `gcd` along sequential chains).

## Algebraic Contract & Preconditions
| Property | `Divisibility` | `DualDivisibility` |
| :--- | :--- | :--- |
| **Carrier type (`T`)** | `uint64` (`comparable`) | `uint64` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `gcd(a, b)` / `0` | `lcm(a, b)` / `1` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `lcm(a, b)` / `1` | `gcd(a, b)` / `0` |
| **`Star` ($a^*$)** | `1` | `0` |
| **Commutative / Idempotent?** | Commutative, idempotent | Commutative, idempotent |
| **Lean 4 Class** | `ConwayStarSemiring ℕ` (`divisibilityConway`) | `ConwayStarSemiring ℕ` (`dualDivisibilityConway`) |
| **Guard / Precondition** | `DivisibilityGuard()` (checks `uint64` `lcm` overflow) | `DualDivisibilityGuard()` (checks `uint64` `lcm` overflow) |

## Known Hazards & Numerical Traps
- **`uint64` overflow in `lcm(a, b)`:** Even small coprime integers can overflow `uint64` after several sequential `lcm` steps. `lcmUint64` divides by `gcd(a, b)` first (`(a / g) * b`) but wraps silently on overflow; overflow detection lives in `WillLCMOverflow`, `MacroHyperperiodOverflows`, and the 2×2 `CheckPair` hooks of `DivisibilityGuard` / `DualDivisibilityGuard`.
- **Zero convention:** In `Divisibility`, `0` is the absorbing unreachable element (`gcd(0, a) = a`, `lcm(0, a) = 0`); in `DualDivisibility`, `0` is the multiplicative identity (`gcd(0, a) = a`) and `1` is the additive zero (`lcm(1, a) = a`).

## Verified Primary References
- Distributive lattice / divisibility semiring — https://en.wikipedia.org/wiki/Distributive_lattice
- Gondran & Minoux (2008), *Graphs, Dioids and Semirings* — https://link.springer.com/book/10.1007/978-0-387-75450-5

## Implementation & Verification
- Go: `go/semiring/divisibility.go`, `go/semiring/divisibility_test.go`, `go/reducer/guards.go` (`DivisibilityGuard`, `DualDivisibilityGuard`)
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`divisibilityConway`, `dualDivisibilityConway`)

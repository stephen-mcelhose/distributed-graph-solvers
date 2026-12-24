// Package semiring defines the generic [Semiring] interface and concrete dioid
// implementations for algebraic graph state reduction.
//
// # Core Contract
//
// A [Semiring] supplies five scalar primitives over a value type T:
//
//   - Plus (⊕): combines alternative paths (choice, relaxation, or summation).
//   - Times (⊗): chains sequential edge weights along a path.
//   - Zero (0): additive identity representing no path / unreachable.
//   - One (1): multiplicative identity representing a zero-cost / identity hop.
//   - Star (*): Kleene closure a* = ⊕_{k=0}^∞ a^k over self-loops and cycles.
//
// # Included Semirings
//
//   - Graph optimization: [TropicalMinPlus], [TropicalMaxPlus], [Bottleneck]
//   - Scientific computing: [LinearField]
//   - Probabilistic inference: [MaxProduct], [SumProduct], [Log]
//   - Formal verification & logic: [Boolean], [Regexp]
//   - Database lineage: [Provenance]
//   - Combinators: [Product], [Lexicographic] over [Tuple]
package semiring

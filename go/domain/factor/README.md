# `go/domain/factor` — Graphical Model Variable Elimination

Thin domain adapter over [`go/reducer`](../../reducer) and [`semiring.SumProduct`](../../semiring/sumproduct.go#L11) for marginalizing interior hidden state assignments onto separator/query variables (`SeparatorStates` / `CapturingStates`).

## Domain Prose Read-Aloud

### Interior Variable Marginalization ([`MarginalizeInterior`](factor.go#L60))
1. Validate every [`Potential`](factor.go#L14) in [`FactorGraph`](factor.go#L22) is finite and non-negative ([`validatePotentials`](factor.go#L76)).
2. Translate potentials into a [`SemiringGraph`](../../reducer/semiring_scatter.go#L26) ([`buildFactorSemiringGraph`](factor.go#L85)), dispatch single-domain or zoned parallel elimination ([`reduceFactorGraph`](factor.go#L101)) under [`SumProduct`](../../semiring/sumproduct.go#L11), and return [`MarginalTable`](factor.go#L29) with lookup via [`MarginalTable.At`](factor.go#L36).

## Worked Source Example
See [`Example_kollerFriedmanChain`](example_test.go#L23), reproducing a chain Bayesian network ($A \to B \to C \to D$) in the style of Daphne Koller & Nir Friedman, *Probabilistic Graphical Models: Principles and Techniques* (Chapter 9). Eliminating interior states $B$ and $C$ produces exact marginals $P(D=0 \mid A=0) = 0.648$ and $P(D=1 \mid A=0) = 0.352$.

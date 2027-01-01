# `go/domain/factor` — Graphical Model Variable Elimination

Thin domain adapter over [`go/reducer`](https://github.com/stephen-mcelhose/star-schur/tree/v0.2.0/reducer) and [`semiring.SumProduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/semiring/sumproduct.go#L11) for marginalizing interior hidden state assignments onto separator/query variables (`SeparatorStates` / `CapturingStates`).

## Domain Prose Read-Aloud

### Interior Variable Marginalization ([`MarginalizeInterior`](factor.go#L47))
1. Validate every [`Potential`](factor.go#L13) in [`FactorGraph`](factor.go#L21) is finite and non-negative ([`validatePotentials`](factor.go#L62)).
2. Translate potentials into a [`PotentialGraph`](solvers.go#L17) ([`buildFactorSemiringGraph`](factor.go#L71)), dispatch single-domain or zoned parallel elimination via [`NewMarginalizeSolver`](solvers.go#L29) under [`SumProduct`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/semiring/sumproduct.go#L11), and return [`MarginalTable`](factor.go#L28) with lookup via [`MarginalTable.At`](factor.go#L35).

## Worked Source Example
See [`Example_kollerFriedmanChain`](example_test.go#L23), reproducing a chain Bayesian network ($A \to B \to C \to D$) in the style of Daphne Koller & Nir Friedman, *Probabilistic Graphical Models: Principles and Techniques* (Chapter 9). Eliminating interior states $B$ and $C$ produces exact marginals $P(D=0 \mid A=0) = 0.648$ and $P(D=1 \mid A=0) = 0.352$.

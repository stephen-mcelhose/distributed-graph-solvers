# `go/domain/viterbi` — HMM Trellis Reduction & Boundary Decoding

Thin domain adapter over [`go/reducer`](../../reducer) and [`go/semiring`](../../semiring) implementing the **Solver → Decoder** split: pre-collapse interior hidden states onto observable checkpoint states (`CheckpointStates` / `CapturingStates`), then step beliefs across the reduced boundary table.

## Domain Prose Read-Aloud

### MAP Path Likelihood Reduction ([`ReduceMAPLikelihoods`](viterbi.go#L100))
1. Validate every [`Transition`](viterbi.go#L15) probability in [`Trellis`](viterbi.go#L23) lies in `[0, 1]` ([`validateProbabilities`](viterbi.go#L137)).
2. Translate transitions into a [`MAPTrellisGraph`](solvers.go#L19) ([`buildTrellisSemiringGraph`](viterbi.go#L174)), dispatch reduction via [`NewMAPTrellisSolver`](solvers.go#L31) under [`MaxProduct`](../../semiring/maxproduct.go#L11) with [`MaxProductGuard`](../../reducer/guards.go#L72), and return [`LikelihoodTable`](viterbi.go#L31) supporting [`LikelihoodTable.At`](viterbi.go#L38) and [`LikelihoodTable.StepMAP`](viterbi.go#L64).

### Log-Space Forward Marginalization ([`ReduceLogMarginals`](viterbi.go#L122))
1. Validate every [`Transition`](viterbi.go#L15) weight is `<= 0.0` ([`validateLogProbabilities`](viterbi.go#L146)); `-Inf` (`Log.Zero()`) is treated as an absent transition and omitted cleanly.
2. Dispatch reduction via [`NewLogForwardMarginalSolver`](solvers.go#L52) under [`Log`](../../semiring/log.go#L11) with [`LogGuard`](../../reducer/guards.go#L92) and return [`LogMarginalTable`](viterbi.go#L46) (separate from `LikelihoodTable` so `StepMAP` cannot be called on log-probabilities).

## Worked Source Example
See [`Example_rabinerWeatherHMM`](example_test.go#L23), reproducing the classic Rainy/Sunny Weather HMM (Rabiner 1989 / Jurafsky & Martin) for `O = [walk, shop, clean]`. Eliminating the 3-day hidden states between `start` and `end` yields the exact Viterbi MAP likelihood `0.01344` (`Sunny → Rainy → Rainy`) and exact forward marginal `P(O) = 0.03361`.

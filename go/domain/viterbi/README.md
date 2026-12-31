# `go/domain/viterbi` — HMM Trellis Reduction & Boundary Decoding

Thin domain adapter over [`go/reducer`](../../reducer) and [`go/semiring`](../../semiring) implementing the **Solver → Decoder** split: pre-collapse interior hidden states onto observable checkpoint states (`CheckpointStates` / `CapturingStates`), then step beliefs across the reduced boundary table.

## Domain Prose Read-Aloud

### MAP Path Likelihood Reduction ([`ReduceMAPLikelihoods`](viterbi.go#L117))
1. Validate every [`Transition`](viterbi.go#L16) probability in [`Trellis`](viterbi.go#L24) lies in `[0, 1]` ([`validateProbabilities`](viterbi.go#L156)).
2. Translate transitions into a [`SemiringGraph`](../../reducer/semiring_scatter.go#L26) ([`buildTrellisSemiringGraph`](viterbi.go#L193)), dispatch reduction ([`reduceTrellis`](viterbi.go#L209)) under [`MaxProduct`](../../semiring/maxproduct.go#L11) with [`MaxProductGuard`](../../reducer/guards.go#L51), and return [`LikelihoodTable`](viterbi.go#L32) supporting [`LikelihoodTable.At`](viterbi.go#L39) and [`LikelihoodTable.StepMAP`](viterbi.go#L81).

### Log-Space Forward Marginalization ([`ReduceLogMarginals`](viterbi.go#L140))
1. Validate every [`Transition`](viterbi.go#L16) weight is `<= 0.0` ([`validateLogProbabilities`](viterbi.go#L165)); `-Inf` (`Log.Zero()`) is treated as an absent transition and omitted cleanly.
2. Dispatch reduction ([`reduceTrellis`](viterbi.go#L209)) under [`Log`](../../semiring/log.go#L11) with [`LogGuard`](../../reducer/guards.go#L73) and return [`LogMarginalTable`](viterbi.go#L47) (separate from `LikelihoodTable` so `StepMAP` cannot be called on log-probabilities).

## Worked Source Example
See [`Example_rabinerWeatherHMM`](example_test.go#L23), reproducing the classic Rainy/Sunny Weather HMM (Rabiner 1989 / Jurafsky & Martin) for `O = [walk, shop, clean]`. Eliminating the 3-day hidden states between `start` and `end` yields the exact Viterbi MAP likelihood `0.01344` (`Sunny → Rainy → Rainy`) and exact forward marginal `P(O) = 0.03361`.

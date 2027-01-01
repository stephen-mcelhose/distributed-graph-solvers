# `go/domain/kron` — Electrical Network Laplacian Kron Reduction

Thin domain adapter over [`graph.BuildWeightedLaplacian`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/graph/laplacian.go#L26) and [`reducer.StateReducer`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/reducer/reducer.go#L29) for eliminating passive interior load buses onto retained generator/tie boundary buses (`BoundaryBuses` / `CapturingStates`).

## Domain Prose Read-Aloud

### Grid Kron Reduction ([`ReduceGrid`](kron.go#L59))
1. Convert electrical [`Line`](kron.go#L12) admittances into [`UndirectedEdge`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/graph/laplacian.go#L10)s ([`toUndirectedEdges`](kron.go#L89)) and assemble the validated weighted graph Laplacian via [`BuildWeightedLaplacian`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/graph/laplacian.go#L26).
2. Construct a validated [`StateReducer`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/reducer/reducer.go#L34) under the caller's [`ConditioningPolicy`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/reducer/reducer.go#L15).
3. Dispatch single-domain [`ReduceToCapturingStates`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/reducer/reducer.go#L70) or zoned parallel [`ReduceAcrossSubdomains`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/reducer/reducer.go#L140) and return [`ReducedCircuit`](kron.go#L28) with nodal lookup ([`ReducedCircuit.At`](kron.go#L35)) and synthesized line admittance ([`ReducedCircuit.EffectiveAdmittance`](kron.go#L41)).

## Worked Source Example
See [`Example_doerflerBulloThreeBus`](example_test.go#L22), reproducing the 3-bus network ($y_{12}=1, y_{13}=2, y_{23}=3$) from Florian Dörfler & Francesco Bullo, *Kron Reduction of Graphs with Applications to Electrical Networks* (IEEE TCAS-I, 2013). Eliminating passive bus 3 synthesizes $Y_{\text{red}} = \begin{pmatrix} 2.2 & -2.2 \\ -2.2 & 2.2 \end{pmatrix}$ (effective admittance $2.2\text{ S}$), preserving exact zero row sums and effective resistance.

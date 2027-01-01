# `go/domain/routing` — Network Path & Capacity Reduction

Thin domain adapter over [`go/reducer`](https://github.com/stephen-mcelhose/star-schur/tree/v0.3.1/reducer) and [`go/semiring`](https://github.com/stephen-mcelhose/star-schur/tree/v0.3.1/semiring) for eliminating interior transit routers onto designated border routers (`BoundaryRouters` / `CapturingStates`).

## Domain Prose Read-Aloud

### Shortest-Path Latency ([`ReduceShortestPaths`](routing.go#L67))
1. Validate every [`Link`](routing.go#L15) weight is finite ([`validateFiniteLinks`](routing.go#L121)).
2. Translate the [`Topology`](routing.go#L23) into a [`ShortestPathGraph`](solvers.go#L29) ([`buildFloatSemiringGraph`](routing.go#L139)) and dispatch single-domain or zoned parallel reduction via [`NewShortestPathSolver`](solvers.go#L47) under [`TropicalMinPlus`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/semiring/tropical.go#L10) with [`TropicalMinPlusGuard`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/reducer/guards.go#L52).
3. Return the reduced [`RouteTable`](routing.go#L31) with safe router lookup via [`RouteTable.At`](routing.go#L38).

### Widest-Path Capacity ([`ReduceWidestPaths`](routing.go#L89))
1. Validate every [`Link`](routing.go#L15) capacity is finite and non-negative ([`validateNonNegativeLinks`](routing.go#L130)).
2. Translate the [`Topology`](routing.go#L23) into a [`WidestPathGraph`](solvers.go#L69) ([`buildFloatSemiringGraph`](routing.go#L139)) and dispatch reduction via [`WidestPathSolver`](solvers.go#L72) under [`Bottleneck`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/semiring/bottleneck.go#L11).
3. Return the maximum bottleneck capacity [`RouteTable`](routing.go#L31).

### Multi-Objective Cost & Hop Tie-Breaking ([`ReduceLowestCostFewestHops`](routing.go#L110))
1. Validate every [`Link`](routing.go#L15) weight is finite and non-negative ([`validateNonNegativeLinks`](routing.go#L130)).
2. Encode each link as `(cost, 1.0)` ([`buildCostHopSemiringGraph`](routing.go#L155)), dispatch reduction via [`NewCostHopSolver`](solvers.go#L90) under [`Lexicographic`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/semiring/lexicographic.go#L13) over `(TropicalMinPlus, TropicalMinPlus)`, and interpret into [`CostHopRouteTable`](routing.go#L49) ([`interpretCostHopTable`](routing.go#L171)).

## Worked Source Example
See [`Example_kuroseRossNetwork`](example_test.go#L20), reproducing the 6-router network ($u, v, w, x, y, z$) from James F. Kurose & Keith W. Ross, *Computer Networking: A Top-Down Approach* (Chapter 5, Link-State Routing). Eliminating all four interior transit routers $\{v, w, x, y\}$ onto border routers $\{u, z\}$:
- **Shortest-path latency (`TropicalMinPlus`):** $u \to z = 4$ (via $u \to x \to y \to z$).
- **Widest-path capacity (`Bottleneck`):** $u \to z = 5$ (via $u \to w \to z$, avoiding the 1-unit bottleneck on $u \to x$).
- **Cost + Hops (`Lexicographic`):** $u \to z = (4, 3\text{ hops})$.

# `go/domain/routing` — Network Path & Capacity Reduction

Thin domain adapter over [`go/reducer`](../../reducer) and [`go/semiring`](../../semiring) for eliminating interior transit routers onto designated border routers (`BoundaryRouters` / `CapturingStates`).

## Domain Prose Read-Aloud

### Shortest-Path Latency ([`ReduceShortestPaths`](routing.go#L91))
1. Validate every [`Link`](routing.go#L15) weight is finite ([`validateFiniteLinks`](routing.go#L151)).
2. Translate the [`Topology`](routing.go#L23) into a [`SemiringGraph`](../../reducer/semiring_scatter.go#L26) ([`buildFloatSemiringGraph`](routing.go#L169)) and dispatch single-domain or zoned parallel reduction ([`reduceWithOptionalZones`](routing.go#L201)) under [`TropicalMinPlus`](../../semiring/tropical.go#L10) with [`TropicalMinPlusGuard`](../../reducer/guards.go#L30).
3. Return the reduced [`RouteTable`](routing.go#L31) with safe router lookup via [`RouteTable.At`](routing.go#L38).

### Widest-Path Capacity ([`ReduceWidestPaths`](routing.go#L114))
1. Validate every [`Link`](routing.go#L15) capacity is finite and non-negative ([`validateNonNegativeLinks`](routing.go#L160)).
2. Translate the [`Topology`](routing.go#L23) into a [`SemiringGraph`](../../reducer/semiring_scatter.go#L26) ([`buildFloatSemiringGraph`](routing.go#L169)) and dispatch reduction ([`reduceWithOptionalZones`](routing.go#L201)) under [`Bottleneck`](../../semiring/bottleneck.go#L11).
3. Return the maximum bottleneck capacity [`RouteTable`](routing.go#L31).

### Multi-Objective Cost & Hop Tie-Breaking ([`ReduceLowestCostFewestHops`](routing.go#L135))
1. Validate every [`Link`](routing.go#L15) weight is finite and non-negative ([`validateNonNegativeLinks`](routing.go#L160)).
2. Encode each link as `(cost, 1.0)` ([`buildCostHopSemiringGraph`](routing.go#L185)), dispatch reduction ([`reduceWithOptionalZones`](routing.go#L201)) under [`Lexicographic`](../../semiring/lexicographic.go#L10) over `(TropicalMinPlus, TropicalMinPlus)`, and interpret into [`CostHopRouteTable`](routing.go#L61) ([`interpretCostHopTable`](routing.go#L213)).

## Worked Source Example
See [`Example_kuroseRossNetwork`](example_test.go#L20), reproducing the 6-router network ($u, v, w, x, y, z$) from James F. Kurose & Keith W. Ross, *Computer Networking: A Top-Down Approach* (Chapter 5, Link-State Routing). Eliminating all four interior transit routers $\{v, w, x, y\}$ onto border routers $\{u, z\}$:
- **Shortest-path latency (`TropicalMinPlus`):** $u \to z = 4$ (via $u \to x \to y \to z$).
- **Widest-path capacity (`Bottleneck`):** $u \to z = 5$ (via $u \to w \to z$, avoiding the 1-unit bottleneck on $u \to x$).
- **Cost + Hops (`Lexicographic`):** $u \to z = (4, 3\text{ hops})$.

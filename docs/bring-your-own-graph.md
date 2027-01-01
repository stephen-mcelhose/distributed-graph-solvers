# Bring Your Own Graph: Thin Wrapper Generator

Want to see how `distributed-graph-solvers` works on **your** system without learning any new math or reading through multiple domain docs?

Copy the prompt block below into any AI assistant (alongside [`semiring/semiring.go`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/semiring/semiring.go), [`semiring/README.md`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/semiring/README.md), and [`reducer/semiring_scatter.go`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/reducer/semiring_scatter.go)), fill in the **4 required questions** (plus optional Q5) using your own team's vocabulary, and it will generate a runnable, idiomatic Go wrapper tailored to your workflow.

---

## Copy-Paste Prompt

```text
You are a Go systems engineer helping me build a thin domain wrapper on top of
`github.com/stephen-mcelhose/star-schur` (`semiring` and `reducer`).

### Core Engine Contract (Do Not Modify)
The engine eliminates all internal nodes not listed in `CapturingStates` and
folds multi-hop paths and internal loops into direct M x M boundary edges using
this interface and these entry points:

```go
// package semiring
type Semiring[T any] interface {
	Plus(a, b T) T  // Merge parallel paths between the same two nodes
	Times(a, b T) T // Chain two back-to-back steps together
	Zero() T        // Identity for Plus (represents "no path exists")
	One() T         // Identity for Times (represents a neutral / passthrough step)
	Star(a T) T     // Kleene closure: collapses an internal self-loop / retry cycle
}

// package reducer
// Single-domain reduction (ignores g.Subdomains):
func ReduceSemiringToCapturingStates[T comparable](
	ctx context.Context,
	rig semiring.Semiring[T],
	g SemiringGraph[T],
	guard SemiringGuard[T],
) (SemiringReductionResult[T], error)

// Parallel scatter-gather reduction across isolated g.Subdomains:
func ReduceSemiringAcrossSubdomains[T comparable](
	ctx context.Context,
	rig semiring.Semiring[T],
	g SemiringGraph[T],
	guard SemiringGuard[T],
) (SemiringReductionResult[T], error)
```

### Your Task
Based on my answers below, generate a complete, runnable Go wrapper (`main.go`
or package + `example_test.go`) plus a small `rapid` law test that:

1. **Validate Q3/Q4 and reuse a built-in rig first:** Before writing code, check
   whether my Q3/Q4 rules actually form a valid semiring (e.g., "average" or
   "median" is not associative, so order of elimination would change the answer).
   If a rule breaks associativity, distributivity, or loop convergence, flag it
   in plain English up front and suggest the closest valid alternative (such as
   `Expectation` for probability-weighted mean latency, or `TropicalMinPlus` for
   fastest path). Then check `star-schur`'s `semiring/README.md` (13 base rigs + 4 composable combinators,
   including `TropicalMinPlus`, `TropicalMaxPlus`, `Bottleneck`, `LinearField`,
   `MaxProduct`, `SumProduct`, `Expectation`, `Log`, `Boolean`, `Regexp`,
   `Provenance`, `Divisibility`, `DualDivisibility`, `ShortLex`, `Product`,
   `Lexicographic`, `Dual`, `VectorDual4`, and `SecondOrderExpectation`; construct
   combinator rigs via `New*` / `MustNew*` so nil base rigs fail fast with
   `ErrNilBaseSemiring`) and
   their matching `reducer.*Guard()` helpers before writing
   a custom `Semiring[T]`. Only define a custom rig if none fit.
2. **Defines idiomatic Go domain types:** Meaningful type aliases/structs for my
   domain (e.g., `ServiceID`, `RouteTable`, `PipelineDAG`, `AgentTrace`) — keep
   `T comparable`, avoid single-letter math struct fields (`P`, `V`), and name
   generic `Semiring[T]` parameters `rig` (or the objective name in callers,
   such as `shortestPath`).
3. **Handles boundary safety explicitly:** Validate inputs once at your public
   wrapper boundary (finite values, non-negative weights, reserved sentinels)
   and wire the matching `SemiringGuard[T]` so negative/divergent cycles, `NaN`,
   or overflows fail fast instead of producing silent garbage.
   - If you write a custom `Semiring[T]`, keep `Plus`/`Times`/`Star` pure math
     and use negated IEEE-754 inequalities (e.g., `if !(a >= 0)`) so `NaN`
     cannot masquerade as a finite identity.
4. **Hides matrix plumbing behind domain-named methods:** Wrap
   `ReduceSemiringToCapturingStates` (or `ReduceSemiringAcrossSubdomains` if Q5
   applies) behind domain verbs (e.g., `AddLink`, `RecordTransition`,
   `CollapseToBoundary`) so callers never touch matrix indices (`r*stride + c`)
   or math terminology.
5. **Includes a small 3-to-4 node example** (2–3 boundary gates + 1–2 internal
   middlemen) and prints the reduced boundary result with a plain-English
   explanation of what got collapsed.
6. **Includes a quick `rapid` algebraic check** (associativity, identities,
   annihilation, distributivity, and `Star` unfolding) if using a custom rig,
   so any subtle bug in `Zero`, `One`, or `Star` is caught immediately.
7. Keep explanations grounded in systems/engineering terms (route tables,
   filters, inlining, rollups) — avoid abstract math jargon.

---

### My System (Fill in these answers before sending)

1. **My 2–3 Boundary Gates** *(the start and end states I actually care about reporting on — `CapturingStates`)*:
   > [e.g., `Ingress` -> `Egress`, or `Raw_Table` -> `Warehouse_Mart`, or `User_Prompt` -> `Verified_Answer` / `Hallucination`]

2. **The Messy Middle I Want to Collapse** *(internal hops, retries, sub-queries, or services I want to inline away)*:
   > [e.g., internal load balancers, retry loops, staging SQL views, or tool-call steps]

3. **How Two Back-to-Back Steps Combine (`Times`) vs. How Parallel Paths Merge (`Plus`)**:
   > [e.g., "Latencies add up sequentially (`+`), and parallel routes pick the fastest (`min`)" OR "Success probabilities multiply (`*`), and parallel paths add (`+`)"]

4. **What Happens When an Internal Step Retries or Loops (`Star`)**:
   > [e.g., "Ignore positive delay loops (`0`)", "Geometric retry sum (`1 / (1 - p)`)", or "My graph has no loops (DAG)"]

5. **(Optional) Can my messy middle be split into isolated regions?**
   > [e.g., "No — one small graph" OR "Yes — `us-east` and `eu-west` never talk directly except through `Ingress`/`Egress` (`Subdomains` for parallel scatter-gather)"]
```

---

## Reference Examples Already in This Repo

- [`go/domain/routing`](../go/domain/routing/README.md) — Shortest-path (`TropicalMinPlus`), widest-path (`Bottleneck`), and cost/hop (`Lexicographic`) routing.
- [`go/domain/kron`](../go/domain/kron/README.md) — Electrical network Laplacian Kron reduction (`LinearField` / `StateReducer`).
- [`go/domain/netkat`](../go/domain/netkat/README.md) — Packet-forwarding reachability (`Boolean`) and path expressions (`Regexp`).
- [`go/domain/agent`](../go/domain/agent/README.md) — Agentic retry-loop mean/variance, multi-metric burn, goal fitness, and token-trajectory solvers.
- [`go/domain/pipeline`](../go/domain/pipeline/solvers.go) — CI/CD & microservice SLA dwell, variance, critical path, blast radius, throughput, and lineage solvers.
- [`go/domain/factor`](../go/domain/factor/README.md) — Graphical-model interior variable marginalization (`SumProduct`).
- [`go/domain/viterbi`](../go/domain/viterbi/README.md) — HMM trellis MAP reduction (`MaxProduct`) and log-space marginals (`Log`).
- [`streaming/example_test.go`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/streaming/example_test.go) — Live concurrent regional workers feeding a `BoundaryCoordinator` over a Go channel.

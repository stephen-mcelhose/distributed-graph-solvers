# `go/domain/agent` — Agentic Workflow Retry-Loop & Multi-Metric Analysis

Thin domain frontend for measuring **completion rate, mean latency, tail-risk latency standard deviation, hop count, token cost, and surprisal** at declared workflow boundary states (`PromptIngress`, `Resolved`, `EscalatedToHuman`) in a single elimination pass.

## Domain Prose Read-Aloud

- **Tail-Risk Retry-Loop Analysis ([`AnalyzeRetryLoop`](agent.go#L88)):** Convert [`Workflow`](agent.go#L26) [`Transition`](agent.go#L14)s into second-order expectation edges, fold all internal planner/tool/verifier loops onto `BoundaryStates` via [`SecondOrderExpectation`](../../semiring/second_order_expectation.go#L91) and [`SecondOrderExpectationGuard`](../../reducer/guards.go#L258), and return [`RetryLoopSummary`](agent.go#L43) with [`OutcomeStats`](agent.go#L34) lookup via [`RetryLoopSummary.At`](agent.go#L49).
- **4-Channel Single-Pass Multi-Metric Analysis ([`AnalyzeMultiMetric`](agent.go#L141)):** Pack `(LatencyMS, Hops, TokenCost, Surprisal)` into [`VectorDual4`](../../semiring/dual.go#L80) over `SumProduct`, guard internal retry cycles via [`VectorDual4SumProductGuard`](../../reducer/guards.go#L224), and return [`MultiMetricSummary`](agent.go#L70) with [`MultiMetricSummary.At`](agent.go#L76).

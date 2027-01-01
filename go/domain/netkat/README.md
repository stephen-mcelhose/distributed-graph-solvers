# `go/domain/netkat` — Packet-Forwarding Policy Verification

Thin domain adapter over [`go/reducer`](https://github.com/stephen-mcelhose/star-schur/tree/v0.2.0/reducer) and [`go/semiring`](https://github.com/stephen-mcelhose/star-schur/tree/v0.2.0/semiring) for verifying end-to-end reachability and synthesizing symbolic path expressions between ingress/egress boundary ports (`BoundaryPorts` / `CapturingStates`).

## Domain Prose Read-Aloud

### Reachability Verification ([`VerifyReachability`](netkat.go#L65))
1. Encode each active forwarding [`Rule`](netkat.go#L21) in [`PolicyGraph`](netkat.go#L29) as a `true` edge ([`buildBooleanPolicyGraph`](netkat.go#L112)).
2. Dispatch single-domain or zoned parallel reduction via [`ReachabilitySolver`](solvers.go#L24) under [`Boolean`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/semiring/boolean.go#L9) and return [`ReachabilityTable`](netkat.go#L36) with port lookup via [`ReachabilityTable.CanReach`](netkat.go#L43).

### Symbolic Path Synthesis ([`SynthesizePathExpressions`](netkat.go#L83))
1. Reject any [`Rule`](netkat.go#L21) using the reserved empty-language sentinel `"∅"` or unescaped regex metacharacters `|`, `(`, `)`, `*` ([`validateRuleLabels`](netkat.go#L99) → `ErrInvalidRuleLabel`).
2. Encode rule labels into a [`PathRegexGraph`](solvers.go#L27) ([`buildRegexpPolicyGraph`](netkat.go#L128)), dispatch reduction via [`PathRegexSolver`](solvers.go#L30) under [`Regexp`](https://github.com/stephen-mcelhose/star-schur/blob/v0.2.0/semiring/regexp.go#L11), and return [`PathExpressionTable`](netkat.go#L48) with lookup via [`PathExpressionTable.PathExpression`](netkat.go#L56).

## Worked Source Example
See [`Example_andersonNetKATFirewall`](example_test.go#L19), modeled after Carolyn Jane Anderson et al., *NetKAT: Semantic Foundations for Networks* (POPL 2014). Eliminating interior switches verifies HTTP reaches the trusted egress port via `http.fw.allow` while dropped SSH traffic is isolated (`false` / `∅`).

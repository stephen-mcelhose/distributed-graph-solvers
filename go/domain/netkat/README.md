# `go/domain/netkat` — Packet-Forwarding Policy Verification

Thin domain adapter over [`go/reducer`](../../reducer) and [`go/semiring`](../../semiring) for verifying end-to-end reachability and synthesizing symbolic path expressions between ingress/egress boundary ports (`BoundaryPorts` / `CapturingStates`).

## Domain Prose Read-Aloud

### Reachability Verification ([`VerifyReachability`](netkat.go#L73))
1. Encode each active forwarding [`Rule`](netkat.go#L21) in [`PolicyGraph`](netkat.go#L29) as a `true` edge ([`buildBooleanPolicyGraph`](netkat.go#L120)).
2. Dispatch single-domain or zoned parallel reduction ([`reducePolicyGraph`](netkat.go#L152)) under [`Boolean`](../../semiring/boolean.go#L9) and return [`ReachabilityTable`](netkat.go#L36) with port lookup via [`ReachabilityTable.CanReach`](netkat.go#L43).

### Symbolic Path Synthesis ([`SynthesizePathExpressions`](netkat.go#L91))
1. Reject any [`Rule`](netkat.go#L21) using the reserved empty-language sentinel `"∅"` or unescaped regex metacharacters `|`, `(`, `)`, `*` ([`validateRuleLabels`](netkat.go#L107) → `ErrInvalidRuleLabel`).
2. Encode rule labels into a [`SemiringGraph`](../../reducer/semiring_scatter.go#L26) ([`buildRegexpPolicyGraph`](netkat.go#L136)), dispatch reduction ([`reducePolicyGraph`](netkat.go#L152)) under [`Regexp`](../../semiring/regexp.go#L11), and return [`PathExpressionTable`](netkat.go#L52) with lookup via [`PathExpressionTable.PathExpression`](netkat.go#L60).

## Worked Source Example
See [`Example_andersonNetKATFirewall`](example_test.go#L19), modeled after Carolyn Jane Anderson et al., *NetKAT: Semantic Foundations for Networks* (POPL 2014). Eliminating interior switches verifies HTTP reaches the trusted egress port via `http.fw.allow` while dropped SSH traffic is isolated (`false` / `∅`).

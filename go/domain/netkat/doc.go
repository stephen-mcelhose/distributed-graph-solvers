// Package netkat provides a thin domain adapter for packet-forwarding policy
// reachability and path-expression synthesis over [reducer] and [semiring],
// modeled after Anderson et al. (POPL 2014, "NetKAT: Semantic Foundations for
// Networks").
//
// Callers encode switch match-action forwarding rules as directed [Rule] edges
// between switch/port locations and designate ingress/egress ports as
// [graph.CapturingStates]. Eliminating all interior switch hops produces either
// a [ReachabilityTable] ([semiring.Boolean]) or a [PathExpressionTable]
// ([semiring.Regexp]).
package netkat

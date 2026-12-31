package netkat

import (
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Domain metric aliases for packet-forwarding policy verification.
type (
	// RuleActive is the boolean match-action forwarding rule flag.
	RuleActive = bool
	// RuleLabel is the symbolic hop or ACL rule name for regex/provenance synthesis.
	RuleLabel = string
	// Bandwidth is the link capacity permitted by a forwarding rule.
	Bandwidth = float64
	// Hops is the per-rule switch hop count (1.0 per hop).
	Hops = float64
)

// ReachabilityGraph is the switch forwarding topology with RuleActive match-action rules.
type ReachabilityGraph = reducer.Graph[RuleActive]

// ReachabilitySolver is the boolean solver verifying ingress-to-egress packet reachability (zero-value safe).
type ReachabilitySolver = reducer.Solver[RuleActive, semiring.Boolean]

// PathRegexGraph is the switch forwarding topology labeled with symbolic RuleLabel names.
type PathRegexGraph = reducer.Graph[RuleLabel]

// PathRegexSolver is the regexp solver synthesizing regular expressions of valid packet trajectories (zero-value safe).
type PathRegexSolver = reducer.Solver[RuleLabel, semiring.Regexp]

// ACLRuleLineageGraph is the switch forwarding topology labeled with ACL/table RuleLabel identifiers.
type ACLRuleLineageGraph = reducer.Graph[RuleLabel]

// ACLRuleLineageSolver is the provenance solver tracing which ACL rules can affect egress traffic (zero-value safe).
type ACLRuleLineageSolver = reducer.Solver[RuleLabel, semiring.Provenance]

// PolicyBandwidthSolver is the bottleneck solver for maximum path Bandwidth permitted by forwarding rules (zero-value safe).
type PolicyBandwidthSolver = reducer.Solver[Bandwidth, semiring.Bottleneck]

// MinHopPolicySolver is the min-plus solver for fewest switch Hops among valid forwarding paths.
type MinHopPolicySolver = reducer.Solver[Hops, semiring.TropicalMinPlus]

// NewMinHopPolicySolver constructs a guarded TropicalMinPlus solver for minimum-hop forwarding policies.
func NewMinHopPolicySolver() MinHopPolicySolver {
	return MinHopPolicySolver{Rig: semiring.TropicalMinPlus{}, Guard: reducer.TropicalMinPlusGuard()}
}

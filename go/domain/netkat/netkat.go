package netkat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// ErrInvalidRuleLabel is returned when a Rule.Label uses the reserved empty-language
// sentinel "∅" or contains unescaped regex metacharacters (|, (, ), *).
var ErrInvalidRuleLabel = errors.New("invalid rule label")

// Rule represents an active switch forwarding hop from Source to Target.
// Label names the hop/predicate for symbolic path synthesis (e.g., "fw", "eth1");
// an empty Label represents an epsilon (0-symbol) forwarding hop in Regexp mode.
type Rule struct {
	Source graph.NodeID
	Target graph.NodeID
	Label  string
}

// PolicyGraph defines a switch forwarding topology with designated BoundaryPorts
// (ingress/egress CapturingStates) and optional Zones (Subdomains).
type PolicyGraph struct {
	BoundaryPorts graph.CapturingStates
	Rules         []Rule
	Zones         map[graph.NodeID]graph.SubdomainID
}

// ReachabilityTable holds the M×M Boolean reachability matrix on BoundaryPorts.
type ReachabilityTable struct {
	BoundaryPorts     graph.CapturingStates
	Reachable         [][]bool
	EliminationPasses int
}

// CanReach reports whether any forwarding path connects ingress to egress.
func (t ReachabilityTable) CanReach(ingress, egress graph.NodeID) (bool, bool) {
	r, c := portIndices(t.BoundaryPorts, ingress, egress)
	if r < 0 || c < 0 || r >= len(t.Reachable) || c >= len(t.Reachable[r]) {
		return false, false
	}
	return t.Reachable[r][c], true
}

// PathExpressionTable holds the M×M synthesized regular-expression matrix on BoundaryPorts.
type PathExpressionTable struct {
	BoundaryPorts     graph.CapturingStates
	Expressions       [][]string
	EliminationPasses int
}

// PathExpression returns the synthesized regular expression describing all
// forwarding paths from ingress to egress ("∅" when unreachable).
func (t PathExpressionTable) PathExpression(ingress, egress graph.NodeID) (string, bool) {
	r, c := portIndices(t.BoundaryPorts, ingress, egress)
	if r < 0 || c < 0 || r >= len(t.Expressions) || c >= len(t.Expressions[r]) {
		return "", false
	}
	return t.Expressions[r][c], true
}

// VerifyReachability eliminates all interior switch hops in policy using
// [semiring.Boolean] (∨, ∧) and returns end-to-end reachability between every
// pair of BoundaryPorts:
//
//	S = A ∨ (B ∧ D* ∧ C)
func VerifyReachability(ctx context.Context, policy PolicyGraph) (ReachabilityTable, error) {
	sg := buildBooleanPolicyGraph(policy)
	res, err := reducePolicyGraph(ctx, semiring.Boolean{}, sg)
	if err != nil {
		return ReachabilityTable{}, err
	}
	return ReachabilityTable{
		BoundaryPorts:     res.CapturingStates,
		Reachable:         res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

// SynthesizePathExpressions eliminates all interior switch hops in policy using
// [semiring.Regexp] (|, ·, *) and returns the regular expression of all valid
// packet trajectories between every pair of BoundaryPorts.
//
// Rule labels MUST NOT equal the empty-language sentinel "∅".
func SynthesizePathExpressions(ctx context.Context, policy PolicyGraph) (PathExpressionTable, error) {
	if err := validateRuleLabels(policy.Rules); err != nil {
		return PathExpressionTable{}, err
	}
	sg := buildRegexpPolicyGraph(policy)
	res, err := reducePolicyGraph(ctx, semiring.Regexp{}, sg)
	if err != nil {
		return PathExpressionTable{}, err
	}
	return PathExpressionTable{
		BoundaryPorts:     res.CapturingStates,
		Expressions:       res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

func validateRuleLabels(rules []Rule) error {
	emptyLang := semiring.Regexp{}.Zero()
	for _, rule := range rules {
		if rule.Label == emptyLang {
			return fmt.Errorf("%w: rule (%d -> %d) cannot use reserved empty-language sentinel %q", ErrInvalidRuleLabel, rule.Source, rule.Target, emptyLang)
		}
		if strings.ContainsAny(rule.Label, "|()*") {
			return fmt.Errorf("%w: rule (%d -> %d) label %q contains reserved regex metacharacter", ErrInvalidRuleLabel, rule.Source, rule.Target, rule.Label)
		}
	}
	return nil
}

func buildBooleanPolicyGraph(policy PolicyGraph) reducer.SemiringGraph[bool] {
	edges := make([]reducer.SemiringEdge[bool], len(policy.Rules))
	for i, rule := range policy.Rules {
		edges[i] = reducer.SemiringEdge[bool]{
			SourceNode: rule.Source,
			TargetNode: rule.Target,
			Weight:     true,
		}
	}
	return reducer.SemiringGraph[bool]{
		CapturingStates: policy.BoundaryPorts,
		Edges:           edges,
		Subdomains:      policy.Zones,
	}
}

func buildRegexpPolicyGraph(policy PolicyGraph) reducer.SemiringGraph[string] {
	edges := make([]reducer.SemiringEdge[string], len(policy.Rules))
	for i, rule := range policy.Rules {
		edges[i] = reducer.SemiringEdge[string]{
			SourceNode: rule.Source,
			TargetNode: rule.Target,
			Weight:     rule.Label,
		}
	}
	return reducer.SemiringGraph[string]{
		CapturingStates: policy.BoundaryPorts,
		Edges:           edges,
		Subdomains:      policy.Zones,
	}
}

func reducePolicyGraph[T comparable](
	ctx context.Context,
	s semiring.Semiring[T],
	sg reducer.SemiringGraph[T],
) (reducer.SemiringReductionResult[T], error) {
	if len(sg.Subdomains) > 0 {
		return reducer.ReduceSemiringAcrossSubdomains(ctx, s, sg, reducer.SemiringGuard[T]{})
	}
	return reducer.ReduceSemiringToCapturingStates(ctx, s, sg, reducer.SemiringGuard[T]{})
}

func portIndices(ports graph.CapturingStates, src, dst graph.NodeID) (int, int) {
	r, c := -1, -1
	for i, id := range ports {
		if id == src {
			r = i
		}
		if id == dst {
			c = i
		}
	}
	return r, c
}

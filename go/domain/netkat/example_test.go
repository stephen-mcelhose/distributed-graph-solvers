package netkat_test

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/netkat"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// Example_andersonNetKATFirewall models a firewall waypoint and isolation check
// in the style of Carolyn Jane Anderson et al., "NetKAT: Semantic Foundations
// for Networks" (POPL 2014):
//
//   - Boundary ports (CapturingStates): ingress_http (1), ingress_ssh (2), egress_trusted (3)
//   - Interior switches: sw_edge (10), sw_firewall (11)
//   - HTTP traffic traverses sw_edge -> sw_firewall -> egress_trusted.
//   - SSH traffic enters sw_edge where the firewall drops it (no rule to sw_firewall).
func Example_andersonNetKATFirewall() {
	const (
		ingressHTTP   graph.NodeID = 1
		ingressSSH    graph.NodeID = 2
		egressTrusted graph.NodeID = 3
		swEdge        graph.NodeID = 10
		swFirewall    graph.NodeID = 11
	)

	policy := netkat.PolicyGraph{
		BoundaryPorts: graph.CapturingStates{ingressHTTP, ingressSSH, egressTrusted},
		Rules: []netkat.Rule{
			{Source: ingressHTTP, Target: swEdge, Label: "http."},
			{Source: swEdge, Target: swFirewall, Label: "fw."},
			{Source: swFirewall, Target: egressTrusted, Label: "allow"},
			// SSH has no forwarding rule to sw_edge/sw_firewall (dropped at ingress filter).
		},
	}

	reach, err := netkat.VerifyReachability(context.Background(), policy)
	if err != nil {
		panic(err)
	}
	exprs, err := netkat.SynthesizePathExpressions(context.Background(), policy)
	if err != nil {
		panic(err)
	}

	httpOK, _ := reach.CanReach(ingressHTTP, egressTrusted)
	sshOK, _ := reach.CanReach(ingressSSH, egressTrusted)
	httpExpr, _ := exprs.PathExpression(ingressHTTP, egressTrusted)
	sshExpr, _ := exprs.PathExpression(ingressSSH, egressTrusted)

	fmt.Printf("HTTP reaches trusted: %v (%s)\n", httpOK, httpExpr)
	fmt.Printf("SSH reaches trusted: %v (%s)\n", sshOK, sshExpr)
	// Output:
	// HTTP reaches trusted: true (http.fw.allow)
	// SSH reaches trusted: false (∅)
}

package netkat_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/netkat"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stretchr/testify/require"
)

func TestDomainSolvers(t *testing.T) {
	t.Run("MUST reduce all netkat solver aliases", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 3}

		mhRes, err := netkat.NewMinHopPolicySolver().Reduce(ctx, reducer.Graph[netkat.Hops]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[netkat.Hops]{
				{SourceNode: 1, TargetNode: 2, Weight: 1},
				{SourceNode: 2, TargetNode: 3, Weight: 1},
			},
		})
		require.NoError(t, err)
		mh, _ := mhRes.At(1, 3)
		require.InDelta(t, 2.0, mh, 1e-12)

		var acl netkat.ACLRuleLineageSolver
		aclRes, err := acl.Reduce(ctx, netkat.ACLRuleLineageGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[netkat.RuleLabel]{
				{SourceNode: 1, TargetNode: 2, Weight: "acl1"},
				{SourceNode: 2, TargetNode: 3, Weight: "acl2"},
			},
		})
		require.NoError(t, err)
		gotACL, _ := aclRes.At(1, 3)
		require.Equal(t, "(acl1 · acl2)", gotACL)
	})
}

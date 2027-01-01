package reducer_test

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func ExampleStateReducer_ReduceToCapturingStates() {
	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}

	// Sparse 4-node equilibrium graph where boundary nodes 1 and 2 have no
	// direct edge, but interact indirectly through internal node 3.
	systemGraph := graph.SystemGraph{
		DatasetID:       "sparse_fillin_demo",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []graph.Edge{
			{SourceNode: 1, TargetNode: 1, Weight: 4},
			{SourceNode: 2, TargetNode: 2, Weight: 4},
			{SourceNode: 3, TargetNode: 3, Weight: 2},
			{SourceNode: 4, TargetNode: 4, Weight: 2},
			{SourceNode: 1, TargetNode: 3, Weight: -1},
			{SourceNode: 3, TargetNode: 1, Weight: -1},
			{SourceNode: 2, TargetNode: 3, Weight: -1},
			{SourceNode: 3, TargetNode: 2, Weight: -1},
		},
	}

	operator, err := stateReducer.ReduceToCapturingStates(context.Background(), systemGraph)
	if err != nil {
		panic(err)
	}

	diag, _ := operator.At(1, 1)
	fillIn, _ := operator.At(1, 2)
	fmt.Printf("S[1,1]=%.1f S[1,2]=%.1f passes=%d\n", diag, fillIn, operator.EliminationPasses)
	// Output:
	// S[1,1]=3.5 S[1,2]=-0.5 passes=1
}

func ExampleStateReducer_ReduceAcrossSubdomains() {
	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}

	// Two independent internal subdomains ("west" = {3}, "east" = {4})
	// separated strictly by Capturing States {1, 2}.
	systemGraph := graph.SystemGraph{
		DatasetID:       "scatter_gather_demo",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{1, 2},
		Subdomains: map[graph.NodeID]graph.SubdomainID{
			3: "west",
			4: "east",
		},
		Edges: []graph.Edge{
			{SourceNode: 1, TargetNode: 1, Weight: 4},
			{SourceNode: 2, TargetNode: 2, Weight: 4},
			{SourceNode: 3, TargetNode: 3, Weight: 2},
			{SourceNode: 4, TargetNode: 4, Weight: 2},
			{SourceNode: 1, TargetNode: 3, Weight: -1},
			{SourceNode: 3, TargetNode: 1, Weight: -1},
			{SourceNode: 2, TargetNode: 4, Weight: -1},
			{SourceNode: 4, TargetNode: 2, Weight: -1},
		},
	}

	operator, err := stateReducer.ReduceAcrossSubdomains(context.Background(), systemGraph)
	if err != nil {
		panic(err)
	}

	s11, _ := operator.At(1, 1)
	s22, _ := operator.At(2, 2)
	fmt.Printf("S[1,1]=%.1f S[2,2]=%.1f\n", s11, s22)
	// Output:
	// S[1,1]=3.5 S[2,2]=3.5
}

func ExampleConditionOnBoundarySurvival() {
	leaky := graph.BoundaryOperator{
		DatasetID:       "leaky_markov",
		OperatorFamily:  graph.OperatorFamilyMarkovTransition,
		CapturingStates: graph.CapturingStates{1, 2},
		Values: [][]float64{
			{0.4, 0.4}, // 20% probability leaked out before returning to X
			{0.0, 0.8},
		},
	}

	conditioned, err := reducer.ConditionOnBoundarySurvival(leaky)
	if err != nil {
		panic(err)
	}

	p11, _ := conditioned.At(1, 1)
	p12, _ := conditioned.At(1, 2)
	fmt.Printf("P[1->1|survive]=%.1f P[1->2|survive]=%.1f\n", p11, p12)
	// Output:
	// P[1->1|survive]=0.5 P[1->2|survive]=0.5
}

// Example_hierarchicalAbileneBackbone demonstrates 2-level hierarchical state
// reduction on the public historical 11-PoP, 14-link Internet2 Abilene US
// national research backbone (1999-2007; uniform OC-192 10 Gbps unit hop cost,
// cf. literature benchmark in Orlowski et al., Networks 55(3), 2010):
//
//	[West Region]              [Central Spine]           [East Region]
//	STTL (Seattle) ───┐                               ┌── CHIN (Chicago) ─── NYCM (New York)
//	  │               ├── DNVR ── KSCY (Kansas City) ─┤                        │
//	SNVA (Sunnyvale) ─┘             │                 └── IPLS (Indianapolis)  │
//	  │                             │                       │                  │
//	LOSA (Los Angeles) ────────── HSTN (Houston) ──────── ATLA (Atlanta) ─── WASH (D.C.)
//
// Level 1 reduces the West and East regional rings independently down to their
// gateway and border PoPs. Level 2 lifts those regional summaries onto the
// shared {KSCY, HSTN} central spine with MustMergeSemiringReductions and
// eliminates the four regional border PoPs {DNVR, LOSA} and {IPLS, ATLA} in
// parallel via ReduceSemiringAcrossSubdomains. Finally, lifting the 4-node
// spine operator with MustSemiringReductionResultToSemiringGraph and
// eliminating {KSCY, HSTN} yields the exact coast-to-coast hop count STTL -> NYCM.
func Example_hierarchicalAbileneBackbone() {
	const (
		// West regional PoPs.
		sttlSeattle    graph.NodeID = 1
		snvaSunnyvale  graph.NodeID = 2
		losaLosAngeles graph.NodeID = 3
		dnvrDenver     graph.NodeID = 4

		// Central transit spine hubs (shared bus separating West and East).
		kscyKansasCity graph.NodeID = 5
		hstnHouston    graph.NodeID = 6

		// East regional PoPs.
		iplsIndianapolis graph.NodeID = 7
		chinChicago      graph.NodeID = 8
		atlaAtlanta      graph.NodeID = 9
		washWashingtonDC graph.NodeID = 10
		nycmNewYork      graph.NodeID = 11
	)

	const oc192HopCost = 1.0

	opticalLink := func(popA, popB graph.NodeID) []reducer.SemiringEdge[float64] {
		return []reducer.SemiringEdge[float64]{
			{SourceNode: popA, TargetNode: popB, Weight: oc192HopCost},
			{SourceNode: popB, TargetNode: popA, Weight: oc192HopCost},
		}
	}

	tropical := semiring.TropicalMinPlus{}
	guard := reducer.TropicalMinPlusGuard()
	ctx := context.Background()

	// Level 1a: West regional ring — eliminate interior PoP SNVA (Sunnyvale),
	// preserving gateway STTL and border PoPs {DNVR, LOSA}.
	var westLinks []reducer.SemiringEdge[float64]
	westLinks = append(westLinks, opticalLink(sttlSeattle, snvaSunnyvale)...)
	westLinks = append(westLinks, opticalLink(sttlSeattle, dnvrDenver)...)
	westLinks = append(westLinks, opticalLink(snvaSunnyvale, dnvrDenver)...)
	westLinks = append(westLinks, opticalLink(snvaSunnyvale, losaLosAngeles)...)

	westRegion := reducer.SemiringGraph[float64]{
		CapturingStates: graph.CapturingStates{sttlSeattle, dnvrDenver, losaLosAngeles},
		Edges:           westLinks,
	}
	westSummary, err := reducer.ReduceSemiringToCapturingStates(ctx, tropical, westRegion, guard)
	if err != nil {
		panic(err)
	}

	// Level 1b: East regional ring — eliminate interior PoPs {CHIN, WASH},
	// preserving gateway NYCM and border PoPs {IPLS, ATLA}.
	var eastLinks []reducer.SemiringEdge[float64]
	eastLinks = append(eastLinks, opticalLink(iplsIndianapolis, chinChicago)...)
	eastLinks = append(eastLinks, opticalLink(chinChicago, nycmNewYork)...)
	eastLinks = append(eastLinks, opticalLink(nycmNewYork, washWashingtonDC)...)
	eastLinks = append(eastLinks, opticalLink(washWashingtonDC, atlaAtlanta)...)
	eastLinks = append(eastLinks, opticalLink(atlaAtlanta, iplsIndianapolis)...)

	eastRegion := reducer.SemiringGraph[float64]{
		CapturingStates: graph.CapturingStates{nycmNewYork, iplsIndianapolis, atlaAtlanta},
		Edges:           eastLinks,
	}
	eastSummary, err := reducer.ReduceSemiringToCapturingStates(ctx, tropical, eastRegion, guard)
	if err != nil {
		panic(err)
	}

	// Level 2: Lift regional summaries onto the shared {KSCY, HSTN} central spine
	// and eliminate regional border PoPs {DNVR, LOSA} and {IPLS, ATLA} in parallel.
	var centralSpineLinks []reducer.SemiringEdge[float64]
	centralSpineLinks = append(centralSpineLinks, opticalLink(kscyKansasCity, hstnHouston)...)
	centralSpineLinks = append(centralSpineLinks, opticalLink(dnvrDenver, kscyKansasCity)...)
	centralSpineLinks = append(centralSpineLinks, opticalLink(losaLosAngeles, hstnHouston)...)
	centralSpineLinks = append(centralSpineLinks, opticalLink(iplsIndianapolis, kscyKansasCity)...)
	centralSpineLinks = append(centralSpineLinks, opticalLink(atlaAtlanta, hstnHouston)...)

	backboneEndpoints := graph.CapturingStates{
		sttlSeattle, kscyKansasCity, hstnHouston, nycmNewYork,
	}
	transcontinentalGraph := reducer.MustMergeSemiringReductions(
		tropical,
		backboneEndpoints,
		[]reducer.SemiringReductionResult[float64]{westSummary, eastSummary},
		centralSpineLinks,
		[]graph.SubdomainID{"west_region", "east_region"},
	)

	backboneSummary, err := reducer.ReduceSemiringAcrossSubdomains(ctx, tropical, transcontinentalGraph, guard)
	if err != nil {
		panic(err)
	}

	// CapturingStates order: [0]=STTL, [1]=KSCY, [2]=HSTN, [3]=NYCM.
	seattleToKansasCity := backboneSummary.Values[0][1]
	kansasCityToNewYork := backboneSummary.Values[1][3]

	// Level 3: Chain the 4-node spine operator into a final reduction over
	// {STTL, NYCM} to eliminate the {KSCY, HSTN} spine hubs.
	coastToCoastGraph := reducer.MustSemiringReductionResultToSemiringGraph(tropical, backboneSummary, nil)
	coastToCoastGraph.CapturingStates = graph.CapturingStates{sttlSeattle, nycmNewYork}

	coastToCoast, err := reducer.ReduceSemiringToCapturingStates(ctx, tropical, coastToCoastGraph, guard)
	if err != nil {
		panic(err)
	}
	seattleToNewYork := coastToCoast.Values[0][1]

	fmt.Printf("STTL -> KSCY: %.0f hops\n", seattleToKansasCity)
	fmt.Printf("KSCY -> NYCM: %.0f hops\n", kansasCityToNewYork)
	fmt.Printf("STTL -> NYCM: %.0f hops\n", seattleToNewYork)
	// Output:
	// STTL -> KSCY: 2 hops
	// KSCY -> NYCM: 3 hops
	// STTL -> NYCM: 5 hops
}

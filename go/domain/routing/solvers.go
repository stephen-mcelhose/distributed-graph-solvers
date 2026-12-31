package routing

import (
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Domain metric aliases for network routing graphs (zero-cost aliases over primitive types).
type (
	// Latency is the directed link latency (e.g., milliseconds) minimized by shortest-path reduction.
	Latency = float64
	// Cost is the directed link monetary or administrative routing cost.
	Cost = float64
	// Hops is the per-link hop count (typically 1.0 per link).
	Hops = float64
	// Delay is the directed link propagation delay maximized by worst-case delay reduction.
	Delay = float64
	// Bandwidth is the directed link capacity (e.g., Gbps) maximized along the bottleneck link.
	Bandwidth = float64
	// Reliability is the directed link success probability in [0, 1].
	Reliability = float64
	// LinkActive is the boolean link availability flag.
	LinkActive = bool
	// RouteTrace is the encoded router hop sequence along a network route (ShortLex token stream).
	RouteTrace = string
)

// ShortestPathGraph is the directed network topology weighted by link Latency.
type ShortestPathGraph = reducer.Graph[Latency]

// ShortestPathSolver is the min-plus solver for minimum-Latency border-router paths.
type ShortestPathSolver = reducer.Solver[Latency, semiring.TropicalMinPlus]

// LowestCostGraph is the directed network topology weighted by link Cost.
type LowestCostGraph = reducer.Graph[Cost]

// LowestCostSolver is the min-plus solver for minimum-Cost border-router paths.
type LowestCostSolver = reducer.Solver[Cost, semiring.TropicalMinPlus]

// MinHopGraph is the directed network topology weighted by link Hops (1.0 per link).
type MinHopGraph = reducer.Graph[Hops]

// MinHopSolver is the min-plus solver for fewest-Hops border-router paths.
type MinHopSolver = reducer.Solver[Hops, semiring.TropicalMinPlus]

// NewShortestPathSolver constructs a guarded TropicalMinPlus solver for shortest paths.
func NewShortestPathSolver() ShortestPathSolver {
	return ShortestPathSolver{Rig: semiring.TropicalMinPlus{}, Guard: reducer.TropicalMinPlusGuard()}
}

// NewLowestCostSolver constructs a guarded TropicalMinPlus solver for lowest-cost paths.
func NewLowestCostSolver() LowestCostSolver { return NewShortestPathSolver() }

// NewMinHopSolver constructs a guarded TropicalMinPlus solver for minimum-hop paths.
func NewMinHopSolver() MinHopSolver { return NewShortestPathSolver() }

// WorstCaseDelayGraph is the directed network topology weighted by link propagation Delay.
type WorstCaseDelayGraph = reducer.Graph[Delay]

// WorstCaseDelaySolver is the max-plus solver for worst-case end-to-end path Delay.
type WorstCaseDelaySolver = reducer.Solver[Delay, semiring.TropicalMaxPlus]

// NewWorstCaseDelaySolver constructs a guarded TropicalMaxPlus solver for worst-case delay.
func NewWorstCaseDelaySolver() WorstCaseDelaySolver {
	return WorstCaseDelaySolver{Rig: semiring.TropicalMaxPlus{}, Guard: reducer.TropicalMaxPlusGuard()}
}

// WidestPathGraph is the directed network topology weighted by link Bandwidth capacity.
type WidestPathGraph = reducer.Graph[Bandwidth]

// WidestPathSolver is the max-min bottleneck solver for maximum-Bandwidth paths (zero-value safe).
type WidestPathSolver = reducer.Solver[Bandwidth, semiring.Bottleneck]

// MaxLinkSLASolver is the max-min bottleneck solver for highest minimum-link SLA Reliability (zero-value safe).
type MaxLinkSLASolver = reducer.Solver[Reliability, semiring.Bottleneck]

// CostHopGraph is the directed network topology weighted by (Cost, Hops) pairs.
type CostHopGraph = reducer.Graph[semiring.Tuple[Cost, Hops]]

// CostHopSolver is the lexicographic solver minimizing total Cost and breaking ties by fewest Hops.
type CostHopSolver = reducer.Solver[semiring.Tuple[Cost, Hops], semiring.Lexicographic[Cost, Hops]]

// LatencyCostGraph is the directed network topology weighted by (Latency, Cost) pairs.
type LatencyCostGraph = reducer.Graph[semiring.Tuple[Latency, Cost]]

// LatencyCostSolver is the lexicographic solver minimizing Latency and breaking ties by lowest Cost.
type LatencyCostSolver = reducer.Solver[semiring.Tuple[Latency, Cost], semiring.Lexicographic[Latency, Cost]]

// NewCostHopSolver constructs a guarded lexicographic (TropicalMinPlus, TropicalMinPlus) solver.
func NewCostHopSolver() CostHopSolver {
	return CostHopSolver{
		Rig: semiring.Lexicographic[Cost, Hops]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.TropicalMinPlus{},
		},
		Guard: reducer.LexicographicGuard(reducer.TropicalMinPlusGuard(), func(src, dst graph.NodeID, w Hops) error {
			if !(w > math.Inf(-1)) {
				return fmt.Errorf("edge (%d -> %d) has invalid secondary weight %v", src, dst, w)
			}
			return nil
		}),
	}
}

// NewLatencyCostSolver constructs a guarded lexicographic (Latency, Cost) solver.
func NewLatencyCostSolver() LatencyCostSolver { return NewCostHopSolver() }

// RouteReachabilityGraph is the directed network topology with LinkActive availability.
type RouteReachabilityGraph = reducer.Graph[LinkActive]

// RouteReachabilitySolver is the boolean solver for border-to-border connectivity (zero-value safe).
type RouteReachabilitySolver = reducer.Solver[LinkActive, semiring.Boolean]

// MostReliableRouteGraph is the directed network topology weighted by link Reliability in [0, 1].
type MostReliableRouteGraph = reducer.Graph[Reliability]

// MostReliableRouteSolver is the max-product solver for the single highest-Reliability path.
type MostReliableRouteSolver = reducer.Solver[Reliability, semiring.MaxProduct]

// NewMostReliableRouteSolver constructs a guarded MaxProduct solver for most-reliable paths.
func NewMostReliableRouteSolver() MostReliableRouteSolver {
	return MostReliableRouteSolver{Rig: semiring.MaxProduct{}, Guard: reducer.MaxProductGuard()}
}

// ExpectedRouteLatencyGraph is the probabilistic routing graph carrying (probability, weighted latency).
type ExpectedRouteLatencyGraph = reducer.Graph[semiring.ExpectationValue]

// ExpectedRouteLatencySolver is the expectation solver for conditional mean latency over ECMP/failover paths.
type ExpectedRouteLatencySolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// NewExpectedRouteLatencySolver constructs a guarded Expectation solver for expected route latency.
func NewExpectedRouteLatencySolver() ExpectedRouteLatencySolver {
	return ExpectedRouteLatencySolver{Rig: semiring.Expectation{}, Guard: reducer.ExpectationGuard()}
}

// ShortestRouteTraceSolver is the lexicographic solver returning minimum Latency and its exact RouteTrace.
type ShortestRouteTraceSolver = reducer.Solver[semiring.Tuple[Latency, RouteTrace], semiring.Lexicographic[Latency, RouteTrace]]

// NewShortestRouteTraceSolver constructs a guarded (TropicalMinPlus, ShortLex) solver for shortest-route hop traces.
func NewShortestRouteTraceSolver() ShortestRouteTraceSolver {
	return ShortestRouteTraceSolver{
		Rig: semiring.Lexicographic[Latency, RouteTrace]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.ShortLex{},
		},
		Guard: reducer.LexicographicGuard[Latency, RouteTrace](reducer.TropicalMinPlusGuard(), nil),
	}
}

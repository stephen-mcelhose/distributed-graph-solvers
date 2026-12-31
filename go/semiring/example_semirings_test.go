package semiring_test

import (
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// 1. Tropical Min-Plus: Network Latency Routing
func ExampleTropicalMinPlus() {
	minLatency := semiring.TropicalMinPlus{}

	// Two routes from Seattle to Tokyo:
	// Route A: Seattle -> San Jose (18ms) -> Tokyo (105ms)
	// Route B: Seattle -> Direct Trans-Pacific Fiber (118ms)
	seaToSjcMs := 18.0
	sjcToNrtMs := 105.0
	routeAMs := minLatency.Times(seaToSjcMs, sjcToNrtMs)

	routeBMs := 118.0

	fastestLatencyMs := minLatency.Plus(routeAMs, routeBMs)
	zeroHopLoopMs := minLatency.Star(12.0) // Positive latency loop adds cost, so 0 hops wins

	fmt.Printf("Fastest route: %.0fms (loop closure: %.0fms)\n", fastestLatencyMs, zeroHopLoopMs)
	// Output:
	// Fastest route: 118ms (loop closure: 0ms)
}

// 2. Tropical Max-Plus: Critical Path Project Scheduling (PERT/CPM)
func ExampleTropicalMaxPlus() {
	criticalPath := semiring.TropicalMaxPlus{}

	// Two parallel build pipelines before deployment:
	// Backend: Compile (4m) -> Integration Tests (11m)
	// Frontend: Bundle Assets (6m) -> E2E Smoke (7m)
	backendDuration := criticalPath.Times(4.0, 11.0)
	frontendDuration := criticalPath.Times(6.0, 7.0)

	// Deployment cannot start until the slowest bottleneck branch finishes
	criticalPathMinutes := criticalPath.Plus(backendDuration, frontendDuration)

	fmt.Printf("Critical path release time: %.0f minutes\n", criticalPathMinutes)
	// Output:
	// Critical path release time: 15 minutes
}

// 3. Bottleneck: Cloud Storage Data Transfer Bandwidth
func ExampleBottleneck() {
	maxCapacity := semiring.Bottleneck{}

	// Primary link: 10 Gbps NIC -> 40 Gbps Switch -> 25 Gbps Backbone
	primaryGbps := maxCapacity.Times(maxCapacity.Times(10.0, 40.0), 25.0)

	// Backup link: 20 Gbps NIC -> 15 Gbps WAN
	backupGbps := maxCapacity.Times(20.0, 15.0)

	// Pick the route with the highest sustainable throughput
	maxThroughputGbps := maxCapacity.Plus(primaryGbps, backupGbps)

	fmt.Printf("Max sustainable throughput: %.0f Gbps\n", maxThroughputGbps)
	// Output:
	// Max sustainable throughput: 15 Gbps
}

// 4. Linear Field: Markov Chain Absorption / Leontief Input-Output
func ExampleLinearField() {
	linearSolver := semiring.LinearField{}

	// Direct material input ratio in a supply chain (0.20 units recycled per cycle)
	recyclingCoeff := 0.20

	// Total cumulative multiplier across infinite feedback cycles: 1 / (1 - 0.20)
	totalMultiplier := linearSolver.Star(recyclingCoeff)

	// Two demand streams feeding into the factory
	directDemand := 100.0
	exportDemand := linearSolver.Times(50.0, totalMultiplier)
	totalProduction := linearSolver.Plus(directDemand, exportDemand)

	fmt.Printf("Multiplier: %.2f, Total production: %.1f units\n", totalMultiplier, totalProduction)
	// Output:
	// Multiplier: 1.25, Total production: 162.5 units
}

// 5. Max-Product: Speech Recognition / Viterbi State Decoding
func ExampleMaxProduct() {
	viterbi := semiring.MaxProduct{}

	// Hypothesis 1: Phoneme transitions P("k"->"ae") = 0.6, P("ae"->"t") = 0.5
	catLikelihood := viterbi.Times(0.6, 0.5)

	// Hypothesis 2: Phoneme transitions P("k"->"ah") = 0.4, P("ah"->"t") = 0.7
	cutLikelihood := viterbi.Times(0.4, 0.7)

	// Select the single most probable word sequence
	viterbiBestProb := viterbi.Plus(catLikelihood, cutLikelihood)

	fmt.Printf("Most likely phoneme path probability: %.2f\n", viterbiBestProb)
	// Output:
	// Most likely phoneme path probability: 0.30
}

// 6. Sum-Product: Bayesian Fault Tree Marginal Probability
func ExampleSumProduct() {
	marginalize := semiring.SumProduct{}

	// Two mutually exclusive failure modes causing a service outage:
	// Mode A: Primary DB fail (0.02) AND Failover timeout (0.10)
	dbOutageProb := marginalize.Times(0.02, 0.10)

	// Mode B: DNS provider outage (0.005)
	dnsOutageProb := 0.005

	// Total marginal probability of outage across both failure branches
	totalOutageRisk := marginalize.Plus(dbOutageProb, dnsOutageProb)

	fmt.Printf("Total marginal outage risk: %.4f\n", totalOutageRisk)
	// Output:
	// Total marginal outage risk: 0.0070
}

// 7. Log-Semiring: Long-Sequence Hidden Markov Model Forward Pass
func ExampleLog() {
	logProb := semiring.Log{}

	// Log-probabilities ln(p) to prevent floating-point underflow on deep sequences
	logProbSeqA := logProb.Times(math.Log(0.01), math.Log(0.001)) // ln(1e-5)
	logProbSeqB := logProb.Times(math.Log(0.02), math.Log(0.001)) // ln(2e-5)

	// Marginalize in log-space via LogSumExp: ln(1e-5 + 2e-5) = ln(3e-5)
	totalLogLikelihood := logProb.Plus(logProbSeqA, logProbSeqB)

	fmt.Printf("Marginal probability recovered: %.6f\n", math.Exp(totalLogLikelihood))
	// Output:
	// Marginal probability recovered: 0.000030
}

// 8. Boolean: Firewall & Microservice Reachability Verification
func ExampleBoolean() {
	reachability := semiring.Boolean{}

	// Path 1: Edge Proxy -> Auth Service (allowed) -> Billing DB (blocked)
	viaAuthService := reachability.Times(true, false)

	// Path 2: Edge Proxy -> Payment Worker (allowed) -> Billing DB (allowed)
	viaPaymentWorker := reachability.Times(true, true)

	// Can traffic reach Billing DB via at least one valid policy chain?
	canReachBillingDB := reachability.Plus(viaAuthService, viaPaymentWorker)

	fmt.Printf("Billing DB reachable: %v\n", canReachBillingDB)
	// Output:
	// Billing DB reachable: true
}

// 9. Regexp: Protocol State Machine Grammar Synthesis
func ExampleRegexp() {
	pathGrammar := semiring.Regexp{}

	// Protocol handshakes:
	// Option 1: "SYN" -> zero or more "ACK" retries -> "DATA"
	retries := pathGrammar.Star("ACK")
	reliableFlow := pathGrammar.Times("SYN", pathGrammar.Times(retries, "DATA"))

	// Option 2: Fast-open 0-RTT "DATA" packet
	fastOpenFlow := "DATA"

	// Combined protocol grammar
	validSessionGrammar := pathGrammar.Plus(reliableFlow, fastOpenFlow)

	fmt.Printf("Valid session regex: %s\n", validSessionGrammar)
	// Output:
	// Valid session regex: (SYN(ACK)*DATA|DATA)
}

// 10. Provenance: SQL Query Data Lineage & Audit Tracking
func ExampleProvenance() {
	lineage := semiring.Provenance{}

	// Output row derived either by joining Customer row 'c1' with Order 'o9',
	// OR from Manual Override table 'm4'
	joinLineage := lineage.Times("c1", "o9")
	overrideLineage := "m4"

	auditPolynomial := lineage.Plus(joinLineage, overrideLineage)

	fmt.Printf("Row derivation lineage: %s\n", auditPolynomial)
	// Output:
	// Row derivation lineage: ((c1 · o9) + m4)
}

// 11. Product: Coupled Reachability + Lineage Audit
func ExampleProduct() {
	auditRig := semiring.Product[bool, string]{
		SemiringA: semiring.Boolean{},
		SemiringB: semiring.Provenance{},
	}

	// Evaluate policy reachability AND record the symbolic audit trail in one pass
	branch1 := auditRig.Times(
		semiring.Tuple[bool, string]{First: true, Second: "role_admin"},
		semiring.Tuple[bool, string]{First: true, Second: "grant_s3"},
	)
	branch2 := auditRig.Times(
		semiring.Tuple[bool, string]{First: false, Second: "0"},
		semiring.Tuple[bool, string]{First: true, Second: "1"},
	)

	auditResult := auditRig.Plus(branch1, branch2)

	fmt.Printf("Access allowed: %v | Audit proof: %s\n", auditResult.First, auditResult.Second)
	// Output:
	// Access allowed: true | Audit proof: (role_admin · grant_s3)
}

// 12. Lexicographic: Multi-Criteria Flight Routing (Lowest Fare, Tie-Broken by Fewest Stops)
func ExampleLexicographic() {
	costThenHops := semiring.Lexicographic[float64, float64]{
		SemiringA: semiring.TropicalMinPlus{}, // Primary: Ticket price ($)
		SemiringB: semiring.TropicalMinPlus{}, // Secondary: Layover count
	}

	// Itinerary 1: SEA -> ORD ($140, 1 leg) + ORD -> JFK ($140, 1 leg) = ($280, 2 legs)
	oneStopFlight := costThenHops.Times(
		semiring.Tuple[float64, float64]{First: 140.0, Second: 1.0},
		semiring.Tuple[float64, float64]{First: 140.0, Second: 1.0},
	)

	// Itinerary 2: SEA -> JFK Nonstop ($280, 1 leg)
	nonstopFlight := semiring.Tuple[float64, float64]{First: 280.0, Second: 1.0}

	// Same $280 fare: Lexicographic tie-breaks on Second and picks the 1-leg nonstop
	bestItinerary := costThenHops.Plus(oneStopFlight, nonstopFlight)

	fmt.Printf("Selected fare: $%.0f, Legs: %.0f\n", bestItinerary.First, bestItinerary.Second)
	// Output:
	// Selected fare: $280, Legs: 1
}

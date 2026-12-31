package graph

// NodeID uniquely identifies a state or service node in a system graph.
// NodeIDs are arbitrary domain identifiers (not dense 0..N-1 array offsets).
type NodeID int64

// SubdomainID identifies a logical partition of internal nodes eligible for
// independent parallel state reduction.
type SubdomainID string

// OperatorFamily declares the physical and algebraic meaning of edge weights,
// determining which Schur elimination algebra applies.
type OperatorFamily string

const (
	// OperatorFamilyEquilibrium applies to SPD precision matrices and PSD graph
	// Laplacians with SPD grounded sub-block L_bb (S = A - B * D^-1 * C).
	OperatorFamilyEquilibrium OperatorFamily = "equilibrium_linear_schur"

	// OperatorFamilyMarkovTransition applies to directed row-stochastic transition
	// matrices via the (I - M) shift (P_X = A + B * (I - D)^-1 * C).
	OperatorFamilyMarkovTransition OperatorFamily = "markov_absorbing"

	// OperatorFamilyAcyclicPath applies to directed acyclic graph path weights
	// via the (I - M) shift.
	OperatorFamilyAcyclicPath OperatorFamily = "dag_path"

	// OperatorFamilyTropicalMinPlus (EXPERIMENTAL) applies to shortest-path and
	// minimum-cost graphs in the (min, +) semiring via Kleene-star closure
	// (S = A min (B + D* + C)). Lossless for minimum cost between Capturing States
	// over Y-internal paths (assuming no negative cycles in Y); lossy for internal
	// argmin path reconstruction. Edge weight 0.0 is a zero-cost edge; missing edges
	// are +Inf.
	OperatorFamilyTropicalMinPlus OperatorFamily = "tropical_min_plus"

	// OperatorFamilyTropicalMaxPlus applies to critical-path / longest-path
	// graphs in the (max, +) semiring via Kleene-star closure.
	OperatorFamilyTropicalMaxPlus OperatorFamily = "tropical_max_plus"

	// OperatorFamilyBottleneck applies to widest-path / maximum-capacity
	// graphs in the (max, min) semiring over non-negative capacities (Zero = 0.0).
	OperatorFamilyBottleneck OperatorFamily = "bottleneck"

	// OperatorFamilySumProduct applies to convergent (+, *) factor/path-sum
	// graphs via Kleene-star closure.
	OperatorFamilySumProduct OperatorFamily = "sum_product"

	// OperatorFamilyMaxProduct applies to MAP / Viterbi (max, *) graphs over [0, 1].
	OperatorFamilyMaxProduct OperatorFamily = "max_product"

	// OperatorFamilyBoolean applies to transitive-closure reachability in (or, and).
	OperatorFamilyBoolean OperatorFamily = "boolean"
)

// IsValid reports whether f is one of the declared algebraic operator families.
func (f OperatorFamily) IsValid() bool {
	switch f {
	case OperatorFamilyEquilibrium,
		OperatorFamilyMarkovTransition,
		OperatorFamilyAcyclicPath,
		OperatorFamilyTropicalMinPlus,
		OperatorFamilyTropicalMaxPlus,
		OperatorFamilyBottleneck,
		OperatorFamilySumProduct,
		OperatorFamilyMaxProduct,
		OperatorFamilyBoolean:
		return true
	default:
		return false
	}
}

// StorageMode declares whether a system graph is represented sparsely (non-zero
// edges only) or densely (all N x N entries materialized).
type StorageMode string

const (
	// StorageModeSparse stores only non-zero edges.
	StorageModeSparse StorageMode = "sparse"
	// StorageModeDense materializes all N x N matrix entries.
	StorageModeDense StorageMode = "dense"
)

// IsValid reports whether m is one of the declared storage modes.
func (m StorageMode) IsValid() bool {
	return m == StorageModeSparse || m == StorageModeDense
}

// Edge represents a single weighted directed coupling from SourceNode to TargetNode.
type Edge struct {
	SourceNode NodeID
	TargetNode NodeID
	Weight     float64
}

// CapturingStates is the ordered list of expert-defined observable boundary nodes
// retained after internal states are eliminated.
type CapturingStates []NodeID

// SystemGraph is an immutable sparse representation of an operational graph.
type SystemGraph struct {
	DatasetID       string
	OperatorFamily  OperatorFamily
	CapturingStates CapturingStates
	Edges           []Edge
	Subdomains      map[NodeID]SubdomainID
}

// BoundaryOperator is the reduced M x M matrix operating strictly over CapturingStates,
// indexed in the exact order specified by CapturingStates.
type BoundaryOperator struct {
	DatasetID         string
	OperatorFamily    OperatorFamily
	CapturingStates   CapturingStates
	Values            [][]float64
	EliminationPasses int
}

// At returns the reduced coupling value between sourceNode and targetNode in the
// BoundaryOperator, or (0, false) if either node is not in CapturingStates.
func (b BoundaryOperator) At(sourceNode, targetNode NodeID) (float64, bool) {
	rowIdx, colIdx := -1, -1
	for i, nodeID := range b.CapturingStates {
		if nodeID == sourceNode {
			rowIdx = i
		}
		if nodeID == targetNode {
			colIdx = i
		}
	}
	if rowIdx < 0 || colIdx < 0 || rowIdx >= len(b.Values) || colIdx >= len(b.Values[rowIdx]) {
		return 0, false
	}
	return b.Values[rowIdx][colIdx], true
}

// BackdoorEdge records an edge crossing two distinct subdomains without passing
// through any Capturing State, violating parallel scatter-gather exactness.
type BackdoorEdge struct {
	Edge            Edge
	SourceSubdomain SubdomainID
	TargetSubdomain SubdomainID
}

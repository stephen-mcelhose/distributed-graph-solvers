package measurement

import (
	"maps"
	"slices"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// TransitionEvent records a directed edge observation (e.g., RPC span or agent handoff).
type TransitionEvent struct {
	StreamID   string
	ObservedAt time.Time
	SourceNode graph.NodeID
	TargetNode graph.NodeID
	Weight     float64
}

// NodeMetricEvent records a single scalar measurement emitted by one node.
type NodeMetricEvent struct {
	StreamID   string
	ObservedAt time.Time
	Node       graph.NodeID
	MetricName string
	Value      float64
}

// WindowSpec identifies a bounded telemetry micro-batch and its Capturing States.
type WindowSpec struct {
	WindowID        string
	StreamID        string
	CapturingStates graph.CapturingStates
	Subdomains      map[graph.NodeID]graph.SubdomainID
}

// SolverEngine identifies the recommended state-reduction execution engine
// selected by pre-flight window hygiene diagnostics.
type SolverEngine string

const (
	// SolverEngineSQLiteInDB recommends running reduction directly inside SQLite
	// for small sparse or tiny dense windows.
	SolverEngineSQLiteInDB SolverEngine = "sqlite_in_db"

	// SolverEngineHybridLocal recommends extracting the window into a local
	// in-memory Go or LAPACK reducer.
	SolverEngineHybridLocal SolverEngine = "hybrid_local_lapack"
)

// HygieneReport summarizes window completeness, covariance conditioning, and
// recommended execution engine before reduction runs. NodeCount is the number
// of distinct (Node, MetricName) scalar variable channels in the window.
type HygieneReport struct {
	NodeCount              int
	RawTimestampCount      int
	CompleteSampleCount    int
	CompletenessRatio      float64
	NeedsTimeBucketing     bool
	NeedsRidgeShrinkage    bool
	RecommendedRidgeLambda float64
	RecommendedEngine      SolverEngine
}

// BuildMarkovTransitionGraph aggregates directed TransitionEvents into a sparse
// row-stochastic SystemGraph ready for Meyer stochastic complementation.
func BuildMarkovTransitionGraph(
	window WindowSpec,
	events []TransitionEvent,
) (graph.SystemGraph, error) {
	if err := validateWindowSpec(window); err != nil {
		return graph.SystemGraph{}, err
	}

	tally, err := accumulateDirectedTransitionCounts(events)
	if err != nil {
		return graph.SystemGraph{}, err
	}

	stochasticEdges := normalizeCountsIntoProbabilities(tally)
	return graph.SystemGraph{
		DatasetID:       window.WindowID,
		OperatorFamily:  graph.OperatorFamilyMarkovTransition,
		CapturingStates: slices.Clone(window.CapturingStates),
		Edges:           stochasticEdges,
		Subdomains:      maps.Clone(window.Subdomains),
	}, nil
}

// DiagnoseMetricWindow inspects raw NodeMetricEvents for ragged timestamps,
// rank-deficient sample windows, and SQLite vs. local solver selection.
func DiagnoseMetricWindow(
	events []NodeMetricEvent,
	storageMode graph.StorageMode,
) (HygieneReport, error) {
	return inspectMetricWindowHygiene(events, storageMode)
}

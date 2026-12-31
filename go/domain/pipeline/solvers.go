package pipeline

import (
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Domain metric aliases for service and data pipelines.
type (
	// Latency is the per-stage execution latency (e.g., milliseconds).
	Latency = float64
	// Throughput is the stage processing capacity (e.g., requests/sec).
	Throughput = float64
	// Probability is the stage transition probability in [0, 1].
	Probability = float64
	// LineageTag is the symbolic upstream stage identifier for provenance tracing.
	LineageTag = string
	// FaultReachable is the boolean upstream-to-boundary fault propagation flag.
	FaultReachable = bool
	// StageTrace is the encoded stage sequence along an execution path (ShortLex token stream).
	StageTrace = string
)

// SLADwellGraph is the service-stage graph carrying transition probability and per-step metric.
type SLADwellGraph = reducer.Graph[semiring.ExpectationValue]

// SLADwellSolver is the expectation solver for completion probability and mean SLA dwell time.
type SLADwellSolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// PipelineCostSolver is the expectation solver for expected compute or dollar cost per request.
type PipelineCostSolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// RetryAmplificationSolver is the expectation solver for expected downstream calls per ingress request.
type RetryAmplificationSolver = reducer.Solver[semiring.ExpectationValue, semiring.Expectation]

// NewSLADwellSolver constructs a guarded Expectation solver for SLA dwell time.
func NewSLADwellSolver() SLADwellSolver {
	return SLADwellSolver{Rig: semiring.Expectation{}, Guard: reducer.ExpectationGuard()}
}

// NewPipelineCostSolver constructs a guarded Expectation solver for expected pipeline cost.
func NewPipelineCostSolver() PipelineCostSolver { return NewSLADwellSolver() }

// NewRetryAmplificationSolver constructs a guarded Expectation solver for retry amplification.
func NewRetryAmplificationSolver() RetryAmplificationSolver { return NewSLADwellSolver() }

// SLAVarianceGraph is the service-stage graph carrying first- and second-moment latency accumulators.
type SLAVarianceGraph = reducer.Graph[semiring.SecondOrderExpectationValue]

// SLAVarianceSolver is the second-order expectation solver for mean and variance of SLA dwell time.
type SLAVarianceSolver = reducer.Solver[semiring.SecondOrderExpectationValue, semiring.SecondOrderExpectation]

// NewSLAVarianceSolver constructs a guarded SecondOrderExpectation solver for SLA dwell variance.
func NewSLAVarianceSolver() SLAVarianceSolver {
	return SLAVarianceSolver{Rig: semiring.SecondOrderExpectation{}, Guard: reducer.SecondOrderExpectationGuard()}
}

// MultiMetricPipelineGraph is the service-stage graph tracking probability plus 4 simultaneous step metrics.
type MultiMetricPipelineGraph = reducer.Graph[semiring.VectorDual4Value[float64]]

// MultiMetricPipelineSolver is the 4-channel dual solver for joint pipeline telemetry.
type MultiMetricPipelineSolver = reducer.Solver[semiring.VectorDual4Value[float64], semiring.VectorDual4[float64]]

// NewMultiMetricPipelineSolver constructs a guarded VectorDual4[SumProduct] solver for 4-channel pipeline metrics.
func NewMultiMetricPipelineSolver() MultiMetricPipelineSolver {
	return MultiMetricPipelineSolver{
		Rig:   semiring.VectorDual4[float64]{Base: semiring.SumProduct{}},
		Guard: reducer.VectorDual4SumProductGuard(),
	}
}

// LineageGraph is the service dependency graph annotated with symbolic LineageTag labels.
type LineageGraph = reducer.Graph[LineageTag]

// LineageSolver is the provenance solver tracing all upstream service combinations affecting an API boundary (zero-value safe).
type LineageSolver = reducer.Solver[LineageTag, semiring.Provenance]

// PipelineThroughputSolver is the bottleneck solver for end-to-end pipeline Throughput capped by the slowest stage (zero-value safe).
type PipelineThroughputSolver = reducer.Solver[Throughput, semiring.Bottleneck]

// BlastRadiusSolver is the boolean reachability solver identifying all boundary endpoints affected by an upstream fault (zero-value safe).
type BlastRadiusSolver = reducer.Solver[FaultReachable, semiring.Boolean]

// BestCaseLatencySolver is the min-plus solver for fastest-path pipeline Latency.
type BestCaseLatencySolver = reducer.Solver[Latency, semiring.TropicalMinPlus]

// CriticalPathSolver is the max-plus solver for the longest Latency dependency chain in a DAG pipeline.
type CriticalPathSolver = reducer.Solver[Latency, semiring.TropicalMaxPlus]

// CompletionProbabilitySolver is the sum-product solver for total Probability of reaching boundary responses.
type CompletionProbabilitySolver = reducer.Solver[Probability, semiring.SumProduct]

// NewBestCaseLatencySolver constructs a guarded TropicalMinPlus solver for best-case latency.
func NewBestCaseLatencySolver() BestCaseLatencySolver {
	return BestCaseLatencySolver{Rig: semiring.TropicalMinPlus{}, Guard: reducer.TropicalMinPlusGuard()}
}

// NewCriticalPathSolver constructs a guarded TropicalMaxPlus solver for critical-path delay.
func NewCriticalPathSolver() CriticalPathSolver {
	return CriticalPathSolver{Rig: semiring.TropicalMaxPlus{}, Guard: reducer.TropicalMaxPlusGuard()}
}

// NewCompletionProbabilitySolver constructs a guarded SumProduct solver for total completion probability.
func NewCompletionProbabilitySolver() CompletionProbabilitySolver {
	return CompletionProbabilitySolver{Rig: semiring.SumProduct{}, Guard: reducer.SumProductGuard()}
}

// CriticalPathTraceSolver is the lexicographic solver returning the longest Latency chain and its exact StageTrace.
type CriticalPathTraceSolver = reducer.Solver[semiring.Tuple[Latency, StageTrace], semiring.Lexicographic[Latency, StageTrace]]

// BestCaseTraceSolver is the lexicographic solver returning the fastest Latency chain and its exact StageTrace.
type BestCaseTraceSolver = reducer.Solver[semiring.Tuple[Latency, StageTrace], semiring.Lexicographic[Latency, StageTrace]]

// NewCriticalPathTraceSolver constructs a guarded (TropicalMaxPlus, ShortLex) solver for critical-path stage traces.
func NewCriticalPathTraceSolver() CriticalPathTraceSolver {
	return CriticalPathTraceSolver{
		Rig: semiring.Lexicographic[Latency, StageTrace]{
			SemiringA: semiring.TropicalMaxPlus{},
			SemiringB: semiring.ShortLex{},
		},
		Guard: reducer.LexicographicGuard[Latency, StageTrace](reducer.TropicalMaxPlusGuard(), nil),
	}
}

// NewBestCaseTraceSolver constructs a guarded (TropicalMinPlus, ShortLex) solver for fastest-path stage traces.
func NewBestCaseTraceSolver() BestCaseTraceSolver {
	return BestCaseTraceSolver{
		Rig: semiring.Lexicographic[Latency, StageTrace]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.ShortLex{},
		},
		Guard: reducer.LexicographicGuard[Latency, StageTrace](reducer.TropicalMinPlusGuard(), nil),
	}
}

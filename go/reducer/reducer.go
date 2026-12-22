package reducer

import (
	"context"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// ConditioningPolicy governs numerical safety checks on 2x2 and 1x1 pivots.
// MaxFrobeniusConditionNumber bounds kappa_F(D) = ||D||_F^2 / |det(D)| (>= 2.0).
// MinScalarPivotRelativeRatio bounds |p_00| / ||M||_F for 1x1 tail pivots.
type ConditioningPolicy struct {
	MaxFrobeniusConditionNumber float64
	MinScalarPivotRelativeRatio float64
}

// DefaultConditioningPolicy returns conservative numerical safety thresholds.
func DefaultConditioningPolicy() ConditioningPolicy {
	return ConditioningPolicy{
		MaxFrobeniusConditionNumber: 1e12,
		MinScalarPivotRelativeRatio: 1e-12,
	}
}

// StateReducer orchestrates algebraic state reduction onto Capturing States.
type StateReducer struct {
	conditioningPolicy ConditioningPolicy
}

// NewStateReducer constructs a validated StateReducer.
func NewStateReducer(policy ConditioningPolicy) (*StateReducer, error) {
	if policy.MaxFrobeniusConditionNumber < 2.0 {
		return nil, fmt.Errorf(
			"max Frobenius condition number must be >= 2.0, got %g",
			policy.MaxFrobeniusConditionNumber,
		)
	}
	if policy.MinScalarPivotRelativeRatio <= 0.0 {
		return nil, fmt.Errorf(
			"min scalar pivot relative ratio must be > 0, got %g",
			policy.MinScalarPivotRelativeRatio,
		)
	}
	return &StateReducer{conditioningPolicy: policy}, nil
}

// BackdoorEdgesError is returned by ReduceAcrossSubdomains when one or more edges
// cross distinct subdomains without passing through Capturing States.
type BackdoorEdgesError struct {
	Edges []graph.BackdoorEdge
}

func (e *BackdoorEdgesError) Error() string {
	return fmt.Sprintf(
		"subdomain boundary audit failed: found %d backdoor edges bypassing capturing states",
		len(e.Edges),
	)
}

// AuditSubdomainBoundaries checks whether any non-zero edge connects two distinct
// internal subdomains without passing through Capturing States.
func AuditSubdomainBoundaries(systemGraph graph.SystemGraph) ([]graph.BackdoorEdge, error) {
	return auditSubdomainBoundaries(systemGraph)
}

// ReduceToCapturingStates eliminates all internal nodes of systemGraph and returns
// the reduced BoundaryOperator aligned strictly to systemGraph.CapturingStates.
func (r *StateReducer) ReduceToCapturingStates(
	ctx context.Context,
	systemGraph graph.SystemGraph,
) (graph.BoundaryOperator, error) {
	if err := validateOperatorFamily(systemGraph.OperatorFamily); err != nil {
		return graph.BoundaryOperator{}, err
	}
	if err := validateFiniteEdges(systemGraph.Edges); err != nil {
		return graph.BoundaryOperator{}, err
	}
	if systemGraph.OperatorFamily == graph.OperatorFamilyTropicalMinPlus {
		return reduceTropicalToCapturingStates(ctx, systemGraph)
	}

	partition, err := partitionIntoCapturingAndInternalNodes(systemGraph)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	workingMatrix := indexSystemGraphByNodeID(systemGraph, partition)

	if isMarkovOrDirectedAcyclicGraph(systemGraph.OperatorFamily) {
		workingMatrix = shiftToFundamentalForm(workingMatrix)
	}

	outcome, err := eliminateInternalNodes(
		ctx,
		workingMatrix,
		partition.internalNodes,
		r.conditioningPolicy,
	)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	boundaryValues := projectOntoCapturingStates(outcome.matrix, partition.capturingStates)
	if isMarkovOrDirectedAcyclicGraph(systemGraph.OperatorFamily) {
		boundaryValues = recoverFromFundamentalForm(boundaryValues)
	}

	return graph.BoundaryOperator{
		DatasetID:         systemGraph.DatasetID,
		OperatorFamily:    systemGraph.OperatorFamily,
		CapturingStates:   partition.capturingStates,
		Values:            boundaryValues,
		EliminationPasses: outcome.passes,
	}, nil
}

// ReduceAcrossSubdomains runs independent parallel state reduction over disjoint
// internal subdomains and gathers their Schur updates onto Capturing States.
// It fails fast with *BackdoorEdgesError if any backdoor cross-subdomain edge exists.
func (r *StateReducer) ReduceAcrossSubdomains(
	ctx context.Context,
	systemGraph graph.SystemGraph,
) (graph.BoundaryOperator, error) {
	if err := validateOperatorFamily(systemGraph.OperatorFamily); err != nil {
		return graph.BoundaryOperator{}, err
	}
	if err := validateFiniteEdges(systemGraph.Edges); err != nil {
		return graph.BoundaryOperator{}, err
	}

	backdoorEdges, err := auditSubdomainBoundaries(systemGraph)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}
	if len(backdoorEdges) > 0 {
		return graph.BoundaryOperator{}, &BackdoorEdgesError{Edges: backdoorEdges}
	}
	if systemGraph.OperatorFamily == graph.OperatorFamilyTropicalMinPlus {
		return reduceTropicalAcrossSubdomains(ctx, systemGraph)
	}

	useFundamentalForm := isMarkovOrDirectedAcyclicGraph(systemGraph.OperatorFamily)

	subdomainJobs, err := splitIntoIndependentSubdomains(systemGraph, useFundamentalForm)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	subdomainUpdates, err := scatterSubdomainEliminations(ctx, subdomainJobs, r.conditioningPolicy)
	if err != nil {
		return graph.BoundaryOperator{}, err
	}

	operator := gatherSubdomainUpdates(systemGraph, subdomainUpdates, useFundamentalForm)
	if useFundamentalForm {
		operator.Values = recoverFromFundamentalForm(operator.Values)
	}
	return operator, nil
}

// ConditionOnBoundarySurvival normalizes each non-zero row of a substochastic
// Markov BoundaryOperator so rows sum to 1.0 (conditional first-return probabilities on X).
func ConditionOnBoundarySurvival(operator graph.BoundaryOperator) (graph.BoundaryOperator, error) {
	if operator.OperatorFamily != graph.OperatorFamilyMarkovTransition {
		return graph.BoundaryOperator{}, fmt.Errorf(
			"survival conditioning requires %q operator family, got %q",
			graph.OperatorFamilyMarkovTransition,
			operator.OperatorFamily,
		)
	}
	return normalizeNonZeroBoundaryRows(operator)
}

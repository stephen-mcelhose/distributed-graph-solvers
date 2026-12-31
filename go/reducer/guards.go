package reducer

import (
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

// CycleHazardError is returned when elimination encounters a cycle or weight
// that causes a semiring's Kleene star closure to diverge (e.g., positive cycles
// in TropicalMaxPlus or probabilities > 1.0 in MaxProduct).
type CycleHazardError struct {
	Domain      string
	PivotNodes  []graph.NodeID
	CycleWeight float64
}

func (e *CycleHazardError) Error() string {
	return fmt.Sprintf(
		"%s divergence hazard detected on internal pivot %v: weight=%g",
		e.Domain,
		e.PivotNodes,
		e.CycleWeight,
	)
}

func checkTropicalMinPlusPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	// Negated IEEE-754 inequalities simultaneously reject negative cycles and NaN.
	if !(p00 >= 0.0) {
		return &NegativeCycleError{PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(p11 >= 0.0) {
		return &NegativeCycleError{PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	if cycleWeight := p01 + p10; !(cycleWeight >= 0.0) {
		return &NegativeCycleError{PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: cycleWeight}
	}
	return nil
}

func checkTropicalMinPlusScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(p00 >= 0.0) {
		return &NegativeCycleError{PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkTropicalMaxPlusPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(p00 <= 0.0) {
		return &CycleHazardError{Domain: "tropical_max_plus", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(p11 <= 0.0) {
		return &CycleHazardError{Domain: "tropical_max_plus", PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	if cycleWeight := p01 + p10; !(cycleWeight <= 0.0) {
		return &CycleHazardError{Domain: "tropical_max_plus", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: cycleWeight}
	}
	return nil
}

func checkTropicalMaxPlusScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(p00 <= 0.0) {
		return &CycleHazardError{Domain: "tropical_max_plus", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkMaxProductPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(0.0 <= p00 && p00 <= 1.0) {
		return &CycleHazardError{Domain: "max_product", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(0.0 <= p11 && p11 <= 1.0) {
		return &CycleHazardError{Domain: "max_product", PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	if cycleWeight := p01 * p10; !(0.0 <= p01 && 0.0 <= p10 && cycleWeight <= 1.0) {
		return &CycleHazardError{Domain: "max_product", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: cycleWeight}
	}
	return nil
}

func checkMaxProductScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(0.0 <= p00 && p00 <= 1.0) {
		return &CycleHazardError{Domain: "max_product", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

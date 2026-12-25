package reducer

import (
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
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

// TropicalMinPlusGuard returns a SemiringGuard that rejects negative self-loops,
// negative 2-cycles, and NaN weights during TropicalMinPlus elimination.
func TropicalMinPlusGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckPair:   checkTropicalMinPlusPivotPair,
		CheckScalar: checkTropicalMinPlusScalarPivot,
	}
}

// TropicalMaxPlusGuard returns a SemiringGuard that rejects positive self-loops,
// positive 2-cycles, and NaN weights during TropicalMaxPlus elimination.
func TropicalMaxPlusGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckPair:   checkTropicalMaxPlusPivotPair,
		CheckScalar: checkTropicalMaxPlusScalarPivot,
	}
}

// MaxProductGuard returns a SemiringGuard that rejects weights outside [0, 1],
// amplifying 2-cycles (> 1.0), and NaN weights during MaxProduct elimination.
func MaxProductGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckPair:   checkMaxProductPivotPair,
		CheckScalar: checkMaxProductScalarPivot,
	}
}

// SumProductGuard returns a SemiringGuard that enforces strict convergence
// (spectral radius < 1) and rejects negative or NaN weights during SumProduct elimination.
func SumProductGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckPair:   checkSumProductPivotPair,
		CheckScalar: checkSumProductScalarPivot,
	}
}

// LogGuard returns a SemiringGuard that enforces strict convergence (log-loop < 0)
// and rejects non-negative or NaN weights during Log-semiring elimination.
func LogGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckPair:   checkLogPivotPair,
		CheckScalar: checkLogScalarPivot,
	}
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
	if !(0.0 <= p01 && p01 <= 1.0) {
		return &CycleHazardError{Domain: "max_product", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01}
	}
	if !(0.0 <= p10 && p10 <= 1.0) {
		return &CycleHazardError{Domain: "max_product", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10}
	}
	return nil
}

func checkMaxProductScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(0.0 <= p00 && p00 <= 1.0) {
		return &CycleHazardError{Domain: "max_product", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkSumProductPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(0.0 <= p00 && p00 < 1.0) {
		return &CycleHazardError{Domain: "sum_product", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(0.0 <= p11 && p11 < 1.0) {
		return &CycleHazardError{Domain: "sum_product", PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	loop00 := p00 + p01*(1.0/(1.0-p11))*p10
	if !(0.0 <= p01 && 0.0 <= p10 && loop00 < 1.0) {
		return &CycleHazardError{Domain: "sum_product", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: loop00}
	}
	return nil
}

func checkSumProductScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(0.0 <= p00 && p00 < 1.0) {
		return &CycleHazardError{Domain: "sum_product", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkLogPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(p00 < 0.0) {
		return &CycleHazardError{Domain: "log", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(p11 < 0.0) {
		return &CycleHazardError{Domain: "log", PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	s := semiring.Log{}
	loop00 := s.Plus(p00, s.Times(p01, s.Times(s.Star(p11), p10)))
	if !(loop00 < 0.0) {
		return &CycleHazardError{Domain: "log", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: loop00}
	}
	return nil
}

func checkLogScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(p00 < 0.0) {
		return &CycleHazardError{Domain: "log", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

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
// negative 2-cycles, and NaN weights on internal elimination pivots (D).
// Note: pivot guards do not inspect boundary edges (A, B, C).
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

// LogGuard returns a SemiringGuard that enforces valid non-positive log-probabilities
// (<= 0.0) and strict convergence (log-loop < 0.0) on internal elimination pivots (D).
// Note: pivot guards do not inspect boundary edges (A, B, C).
func LogGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckPair:   checkLogPivotPair,
		CheckScalar: checkLogScalarPivot,
	}
}

// ExpectationGuard returns a SemiringGuard that enforces strict convergence
// (0 <= Probability < 1, spectral radius rho(D_P) < 1) and finite WeightedValue
// accumulators on internal elimination pivots (D) during Expectation reduction.
// Note: SemiringGuard inspects internal pivot blocks D; callers should validate
// boundary edges (A, B, C) at ingestion if untrusted inputs are possible.
func ExpectationGuard() SemiringGuard[semiring.ExpectationValue] {
	return SemiringGuard[semiring.ExpectationValue]{
		CheckPair:   checkExpectationPivotPair,
		CheckScalar: checkExpectationScalarPivot,
	}
}

// IntegerOverflowError is returned when an integer semiring pivot operation
// (such as lcm(a, b) in Divisibility or DualDivisibility) would overflow uint64.
type IntegerOverflowError struct {
	Domain     string
	PivotNodes []graph.NodeID
	Left       uint64
	Right      uint64
}

func (e *IntegerOverflowError) Error() string {
	return fmt.Sprintf(
		"%s uint64 lcm overflow detected on internal pivot %v: left=%d right=%d",
		e.Domain,
		e.PivotNodes,
		e.Left,
		e.Right,
	)
}

// DivisibilityGuard returns a SemiringGuard that rejects 2x2 pivot pairs whose
// Star2x2 loop lcm(p01, p10) would overflow uint64 (via semiring.WillLCMOverflow).
// Note: pivot guards do not inspect 1x1 scalar pivots or B ⊗ D* ⊗ C Schur updates;
// for full end-to-end overflow immunity, pre-check all edge periods with
// semiring.MacroHyperperiodOverflows(periods...).
func DivisibilityGuard() SemiringGuard[uint64] {
	return SemiringGuard[uint64]{
		CheckPair: checkDivisibilityPivotPair,
	}
}

// DualDivisibilityGuard returns a SemiringGuard that rejects 2x2 pivot pairs whose
// Star2x2 loop lcm(p00, gcd(p01, p10)) would overflow uint64 (via semiring.WillLCMOverflow).
// Note: pivot guards do not inspect 1x1 scalar pivots or parallel Plus lcm updates;
// for full end-to-end overflow immunity, pre-check all edge periods with
// semiring.MacroHyperperiodOverflows(periods...).
func DualDivisibilityGuard() SemiringGuard[uint64] {
	return SemiringGuard[uint64]{
		CheckPair: checkDualDivisibilityPivotPair,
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
	if !(p01 <= 0.0) {
		return &CycleHazardError{Domain: "log", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01}
	}
	if !(p10 <= 0.0) {
		return &CycleHazardError{Domain: "log", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10}
	}
	logRig := semiring.Log{}
	loop00 := logRig.Plus(p00, logRig.Times(p01, logRig.Times(logRig.Star(p11), p10)))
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

func checkExpectationPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 semiring.ExpectationValue,
) error {
	// IEEE-754: x - x == 0.0 is true iff x is finite (rejects NaN and ±Inf).
	// Check Probability and WeightedValue separately so CycleWeight reports the offending value.
	if !(0.0 <= p00.Probability && p00.Probability < 1.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.Probability}
	}
	if !(p00.WeightedValue-p00.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.WeightedValue}
	}
	if !(0.0 <= p11.Probability && p11.Probability < 1.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11.Probability}
	}
	if !(p11.WeightedValue-p11.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11.WeightedValue}
	}
	if !(0.0 <= p01.Probability) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01.Probability}
	}
	if !(p01.WeightedValue-p01.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01.WeightedValue}
	}
	if !(0.0 <= p10.Probability) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10.Probability}
	}
	if !(p10.WeightedValue-p10.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10.WeightedValue}
	}
	loop00Prob := p00.Probability + p01.Probability*(1.0/(1.0-p11.Probability))*p10.Probability
	if !(loop00Prob < 1.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: loop00Prob}
	}
	return nil
}

func checkExpectationScalarPivot(p0ID graph.NodeID, p00 semiring.ExpectationValue) error {
	if !(0.0 <= p00.Probability && p00.Probability < 1.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.Probability}
	}
	if !(p00.WeightedValue-p00.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: "expectation", PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.WeightedValue}
	}
	return nil
}

func checkDivisibilityPivotPair(
	p0ID, p1ID graph.NodeID,
	_, p01, p10, _ uint64,
) error {
	if semiring.WillLCMOverflow(p01, p10) {
		return &IntegerOverflowError{
			Domain:     "divisibility",
			PivotNodes: []graph.NodeID{p0ID, p1ID},
			Left:       p01,
			Right:      p10,
		}
	}
	return nil
}

func checkDualDivisibilityPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, _ uint64,
) error {
	loop := (semiring.DualDivisibility{}).Times(p01, p10)
	if semiring.WillLCMOverflow(p00, loop) {
		return &IntegerOverflowError{
			Domain:     "dual_divisibility",
			PivotNodes: []graph.NodeID{p0ID, p1ID},
			Left:       p00,
			Right:      loop,
		}
	}
	return nil
}

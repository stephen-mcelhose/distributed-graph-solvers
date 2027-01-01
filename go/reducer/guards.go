package reducer

import (
	"errors"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Canonical semiring domain identifiers reported in CycleHazardError and IntegerOverflowError.
const (
	guardDomainTropicalMaxPlus        = "tropical_max_plus"
	guardDomainMaxProduct             = "max_product"
	guardDomainSumProduct             = "sum_product"
	guardDomainLog                    = "log"
	guardDomainExpectation            = "expectation"
	guardDomainLinearField            = "linear_field"
	guardDomainSecondOrderExpectation = "second_order_expectation"
	guardDomainDivisibility           = "divisibility"
	guardDomainDualDivisibility       = "dual_divisibility"
	guardDomainDualSumProduct         = "dual_sum_product"
	guardDomainVectorDual4SumProduct  = "vector_dual4_sum_product"
	guardDomainDualLinearField        = "dual_linear_field"
	guardDomainVectorDual4LinearField = "vector_dual4_linear_field"
	guardDomainDualLog                = "dual_log"
	guardDomainDualTropicalMinPlus    = "dual_tropical_min_plus"
)

// CycleHazardError is returned when elimination encounters a cycle or weight
// that causes a semiring's Kleene star closure to diverge (e.g., positive cycles
// in TropicalMaxPlus or probabilities > 1.0 in MaxProduct).
type CycleHazardError struct {
	Domain      string
	PivotNodes  []graph.NodeID
	CycleWeight float64
}

// Error implements the error interface.
func (e *CycleHazardError) Error() string {
	return fmt.Sprintf(
		"%s divergence hazard detected on internal pivot %v: weight=%g",
		e.Domain,
		e.PivotNodes,
		e.CycleWeight,
	)
}

// TropicalMinPlusGuard returns a SemiringGuard that rejects NaN/-Inf edge weights
// at entry and negative self-loops, negative 2-cycles, and NaN weights on internal pivots (D).
func TropicalMinPlusGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckEdge:   checkTropicalMinPlusEdge,
		CheckPair:   checkTropicalMinPlusPivotPair,
		CheckScalar: checkTropicalMinPlusScalarPivot,
	}
}

// TropicalMaxPlusGuard returns a SemiringGuard that rejects NaN/+Inf edge weights
// at entry and positive self-loops, positive 2-cycles, and NaN weights on internal pivots.
func TropicalMaxPlusGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckEdge:   checkTropicalMaxPlusEdge,
		CheckPair:   checkTropicalMaxPlusPivotPair,
		CheckScalar: checkTropicalMaxPlusScalarPivot,
	}
}

// MaxProductGuard returns a SemiringGuard that rejects weights outside [0, 1],
// amplifying 2-cycles (> 1.0), and NaN weights across all edges and internal pivots.
func MaxProductGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckEdge:   checkMaxProductEdge,
		CheckPair:   checkMaxProductPivotPair,
		CheckScalar: checkMaxProductScalarPivot,
	}
}

// SumProductGuard returns a SemiringGuard that rejects negative, infinite, or NaN
// edge weights at entry and enforces strict convergence (spectral radius < 1) on internal pivots.
func SumProductGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckEdge:   checkSumProductEdge,
		CheckPair:   checkSumProductPivotPair,
		CheckScalar: checkSumProductScalarPivot,
	}
}

// LogGuard returns a SemiringGuard that enforces valid non-positive log-probabilities
// (<= 0.0) on all edges and strict convergence (log-loop < 0.0) on internal pivots (D).
func LogGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckEdge:   checkLogEdge,
		CheckPair:   checkLogPivotPair,
		CheckScalar: checkLogScalarPivot,
	}
}

// ExpectationGuard returns a SemiringGuard that validates non-negative finite
// probabilities and finite WeightedValue accumulators on all edges, and enforces
// strict convergence (spectral radius rho(D_P) < 1) on internal elimination pivots (D).
func ExpectationGuard() SemiringGuard[semiring.ExpectationValue] {
	return SemiringGuard[semiring.ExpectationValue]{
		CheckEdge:   checkExpectationEdge,
		CheckPair:   checkExpectationPivotPair,
		CheckScalar: checkExpectationScalarPivot,
	}
}

const (
	linearFieldPivotEps  = 1e-12
	linearFieldMaxKappaF = 1e12
)

// LinearFieldGuard returns a SemiringGuard that rejects non-finite entries on all
// edges and singular/ill-conditioned pivots during LinearField elimination (e.g., SPD Laplacian
// Fundamental Form reduction). 2x2 pivots enforce scale-invariant Frobenius conditioning
// (κ_F(I - D) <= 1e12, T-01) and relative pivot magnitude on 1 - p11; 1x1 scalar pivots
// enforce |1 - p00| >= 1e-12.
func LinearFieldGuard() SemiringGuard[float64] {
	return SemiringGuard[float64]{
		CheckEdge:   checkLinearFieldEdge,
		CheckPair:   checkLinearFieldPivotPair,
		CheckScalar: checkLinearFieldScalarPivot,
	}
}

func attachPivotNodes(err error, p0ID, p1ID graph.NodeID, isPair bool) error {
	if haz, ok := errors.AsType[*CycleHazardError](err); ok && len(haz.PivotNodes) == 0 {
		if isPair {
			haz.PivotNodes = []graph.NodeID{p0ID, p1ID}
		} else {
			haz.PivotNodes = []graph.NodeID{p0ID}
		}
	}
	return err
}

// DualGuard lifts any base primaryGuard and derivative-domain validator into a
// zero-allocation (happy path) SemiringGuard for DualValue[T]. checkDerivative may
// be nil when the derivative channel has no domain restrictions (e.g., Dual[bool]).
func DualGuard[T comparable](
	primaryGuard SemiringGuard[T],
	checkDerivative func(d T) error,
) SemiringGuard[semiring.DualValue[T]] {
	return SemiringGuard[semiring.DualValue[T]]{
		CheckEdge: func(src, dst graph.NodeID, w semiring.DualValue[T]) error {
			if primaryGuard.CheckEdge != nil {
				if err := primaryGuard.CheckEdge(src, dst, w.Primary); err != nil {
					return err
				}
			}
			if checkDerivative != nil {
				if err := checkDerivative(w.Derivative); err != nil {
					return attachPivotNodes(err, src, dst, src != dst)
				}
			}
			return nil
		},
		CheckPair: func(p0ID, p1ID graph.NodeID, p00, p01, p10, p11 semiring.DualValue[T]) error {
			if primaryGuard.CheckPair != nil {
				if err := primaryGuard.CheckPair(p0ID, p1ID, p00.Primary, p01.Primary, p10.Primary, p11.Primary); err != nil {
					return err
				}
			}
			if checkDerivative != nil {
				if err := checkDerivative(p00.Derivative); err != nil {
					return attachPivotNodes(err, p0ID, p1ID, false)
				}
				if err := checkDerivative(p11.Derivative); err != nil {
					return attachPivotNodes(err, p1ID, p0ID, false)
				}
				if err := checkDerivative(p01.Derivative); err != nil {
					return attachPivotNodes(err, p0ID, p1ID, true)
				}
				if err := checkDerivative(p10.Derivative); err != nil {
					return attachPivotNodes(err, p0ID, p1ID, true)
				}
			}
			return nil
		},
		CheckScalar: func(p0ID graph.NodeID, p00 semiring.DualValue[T]) error {
			if primaryGuard.CheckScalar != nil {
				if err := primaryGuard.CheckScalar(p0ID, p00.Primary); err != nil {
					return err
				}
			}
			if checkDerivative != nil {
				if err := checkDerivative(p00.Derivative); err != nil {
					return attachPivotNodes(err, p0ID, p0ID, false)
				}
			}
			return nil
		},
	}
}

// VectorDual4Guard lifts any base primaryGuard and derivative-domain validator into
// a zero-allocation (happy path) SemiringGuard for VectorDual4Value[T].
func VectorDual4Guard[T comparable](
	primaryGuard SemiringGuard[T],
	checkDerivative func(d T) error,
) SemiringGuard[semiring.VectorDual4Value[T]] {
	return SemiringGuard[semiring.VectorDual4Value[T]]{
		CheckEdge: func(src, dst graph.NodeID, w semiring.VectorDual4Value[T]) error {
			if primaryGuard.CheckEdge != nil {
				if err := primaryGuard.CheckEdge(src, dst, w.Primary); err != nil {
					return err
				}
			}
			if checkDerivative != nil {
				for i := range 4 {
					if err := checkDerivative(w.Derivatives[i]); err != nil {
						return attachPivotNodes(err, src, dst, src != dst)
					}
				}
			}
			return nil
		},
		CheckPair: func(p0ID, p1ID graph.NodeID, p00, p01, p10, p11 semiring.VectorDual4Value[T]) error {
			if primaryGuard.CheckPair != nil {
				if err := primaryGuard.CheckPair(p0ID, p1ID, p00.Primary, p01.Primary, p10.Primary, p11.Primary); err != nil {
					return err
				}
			}
			if checkDerivative != nil {
				for i := range 4 {
					if err := checkDerivative(p00.Derivatives[i]); err != nil {
						return attachPivotNodes(err, p0ID, p1ID, false)
					}
					if err := checkDerivative(p11.Derivatives[i]); err != nil {
						return attachPivotNodes(err, p1ID, p0ID, false)
					}
					if err := checkDerivative(p01.Derivatives[i]); err != nil {
						return attachPivotNodes(err, p0ID, p1ID, true)
					}
					if err := checkDerivative(p10.Derivatives[i]); err != nil {
						return attachPivotNodes(err, p0ID, p1ID, true)
					}
				}
			}
			return nil
		},
		CheckScalar: func(p0ID graph.NodeID, p00 semiring.VectorDual4Value[T]) error {
			if primaryGuard.CheckScalar != nil {
				if err := primaryGuard.CheckScalar(p0ID, p00.Primary); err != nil {
					return err
				}
			}
			if checkDerivative != nil {
				for i := range 4 {
					if err := checkDerivative(p00.Derivatives[i]); err != nil {
						return attachPivotNodes(err, p0ID, p0ID, false)
					}
				}
			}
			return nil
		},
	}
}

// DualSumProductGuard returns a SemiringGuard for Dual[float64]{Base: SumProduct{}}
// enforcing 0 <= Primary < 1 (rho(D_P) < 1) and finite signed Derivative values.
func DualSumProductGuard() SemiringGuard[semiring.DualValue[float64]] {
	return DualGuard(SumProductGuard(), checkFiniteDerivative(guardDomainDualSumProduct))
}

// VectorDual4SumProductGuard returns a SemiringGuard for VectorDual4[float64]{Base: SumProduct{}}
// enforcing 0 <= Primary < 1 (rho(D_P) < 1) and finite signed Derivative values across all 4 channels.
func VectorDual4SumProductGuard() SemiringGuard[semiring.VectorDual4Value[float64]] {
	return VectorDual4Guard(SumProductGuard(), checkFiniteDerivative(guardDomainVectorDual4SumProduct))
}

// DualLinearFieldGuard returns a SemiringGuard for Dual[float64]{Base: LinearField{}}
// enforcing non-singular LinearField pivots and finite signed Derivative values.
func DualLinearFieldGuard() SemiringGuard[semiring.DualValue[float64]] {
	return DualGuard(LinearFieldGuard(), checkFiniteDerivative(guardDomainDualLinearField))
}

// VectorDual4LinearFieldGuard returns a SemiringGuard for VectorDual4[float64]{Base: LinearField{}}
// enforcing non-singular LinearField pivots and finite signed Derivative values across all 4 channels.
func VectorDual4LinearFieldGuard() SemiringGuard[semiring.VectorDual4Value[float64]] {
	return VectorDual4Guard(LinearFieldGuard(), checkFiniteDerivative(guardDomainVectorDual4LinearField))
}

// LexicographicGuard lifts a primary SemiringGuard[A] and an optional secondary
// edge validator onto semiring.Tuple[A, B]. Primary guards enforce cycle convergence
// on Tuple.First; secondaryEdgeCheck validates Tuple.Second on input edges.
func LexicographicGuard[A, B any](
	primaryGuard SemiringGuard[A],
	secondaryEdgeCheck func(src, dst graph.NodeID, w B) error,
) SemiringGuard[semiring.Tuple[A, B]] {
	return SemiringGuard[semiring.Tuple[A, B]]{
		CheckEdge: func(src, dst graph.NodeID, w semiring.Tuple[A, B]) error {
			if primaryGuard.CheckEdge != nil {
				if err := primaryGuard.CheckEdge(src, dst, w.First); err != nil {
					return err
				}
			}
			if secondaryEdgeCheck != nil {
				return secondaryEdgeCheck(src, dst, w.Second)
			}
			return nil
		},
		CheckPair: func(p0, p1 graph.NodeID, d00, d01, d10, d11 semiring.Tuple[A, B]) error {
			if primaryGuard.CheckPair != nil {
				return primaryGuard.CheckPair(p0, p1, d00.First, d01.First, d10.First, d11.First)
			}
			return nil
		},
		CheckScalar: func(p0 graph.NodeID, d00 semiring.Tuple[A, B]) error {
			if primaryGuard.CheckScalar != nil {
				return primaryGuard.CheckScalar(p0, d00.First)
			}
			return nil
		},
	}
}

// DualLogGuard returns a SemiringGuard for Dual[float64]{Base: Log{}} enforcing
// convergent negative log-loops on Primary and Derivative in R U {-Inf} (rejects +Inf and NaN).
func DualLogGuard() SemiringGuard[semiring.DualValue[float64]] {
	return DualGuard(LogGuard(), func(d float64) error {
		if !(d < math.Inf(1)) {
			return &CycleHazardError{Domain: guardDomainDualLog, CycleWeight: d}
		}
		return nil
	})
}

// DualTropicalMinPlusGuard returns a SemiringGuard for Dual[float64]{Base: TropicalMinPlus{}}
// enforcing non-negative cycles on Primary and Derivative in R U {+Inf} (rejects -Inf and NaN).
func DualTropicalMinPlusGuard() SemiringGuard[semiring.DualValue[float64]] {
	return DualGuard(TropicalMinPlusGuard(), func(d float64) error {
		if !(d > math.Inf(-1)) {
			return &CycleHazardError{Domain: guardDomainDualTropicalMinPlus, CycleWeight: d}
		}
		return nil
	})
}

// SecondOrderExpectationGuard returns a SemiringGuard for SecondOrderExpectation
// enforcing 0 <= Probability < 1 (rho(D_P) < 1) and finite moment accumulators.
func SecondOrderExpectationGuard() SemiringGuard[semiring.SecondOrderExpectationValue] {
	return SemiringGuard[semiring.SecondOrderExpectationValue]{
		CheckEdge:   checkSecondOrderExpectationEdge,
		CheckPair:   checkSecondOrderExpectationPivotPair,
		CheckScalar: checkSecondOrderExpectationScalarPivot,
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

// Error implements the error interface.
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
		return &CycleHazardError{Domain: guardDomainTropicalMaxPlus, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(p11 <= 0.0) {
		return &CycleHazardError{Domain: guardDomainTropicalMaxPlus, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	if cycleWeight := p01 + p10; !(cycleWeight <= 0.0) {
		return &CycleHazardError{Domain: guardDomainTropicalMaxPlus, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: cycleWeight}
	}
	return nil
}

func checkTropicalMaxPlusScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(p00 <= 0.0) {
		return &CycleHazardError{Domain: guardDomainTropicalMaxPlus, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkMaxProductPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(0.0 <= p00 && p00 <= 1.0) {
		return &CycleHazardError{Domain: guardDomainMaxProduct, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(0.0 <= p11 && p11 <= 1.0) {
		return &CycleHazardError{Domain: guardDomainMaxProduct, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	if !(0.0 <= p01 && p01 <= 1.0) {
		return &CycleHazardError{Domain: guardDomainMaxProduct, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01}
	}
	if !(0.0 <= p10 && p10 <= 1.0) {
		return &CycleHazardError{Domain: guardDomainMaxProduct, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10}
	}
	return nil
}

func checkMaxProductScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(0.0 <= p00 && p00 <= 1.0) {
		return &CycleHazardError{Domain: guardDomainMaxProduct, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkSumProductPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	return checkSumProductPivotPairWithDomain(guardDomainSumProduct, p0ID, p1ID, p00, p01, p10, p11)
}

func checkSumProductPivotPairWithDomain(
	domain string,
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(0.0 <= p00 && p00 < 1.0) {
		return &CycleHazardError{Domain: domain, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(0.0 <= p11 && p11 < 1.0) {
		return &CycleHazardError{Domain: domain, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	loop00 := p00 + p01*(1.0/(1.0-p11))*p10
	if !(0.0 <= p01 && 0.0 <= p10 && loop00 < 1.0) {
		return &CycleHazardError{Domain: domain, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: loop00}
	}
	return nil
}

func checkSumProductScalarPivot(p0ID graph.NodeID, p00 float64) error {
	return checkSumProductScalarPivotWithDomain(guardDomainSumProduct, p0ID, p00)
}

func checkSumProductScalarPivotWithDomain(domain string, p0ID graph.NodeID, p00 float64) error {
	if !(0.0 <= p00 && p00 < 1.0) {
		return &CycleHazardError{Domain: domain, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkLogPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(p00 < 0.0) {
		return &CycleHazardError{Domain: guardDomainLog, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(p11 < 0.0) {
		return &CycleHazardError{Domain: guardDomainLog, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	if !(p01 <= 0.0) {
		return &CycleHazardError{Domain: guardDomainLog, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01}
	}
	if !(p10 <= 0.0) {
		return &CycleHazardError{Domain: guardDomainLog, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10}
	}
	logRig := semiring.Log{}
	loop00 := logRig.Plus(p00, logRig.Times(p01, logRig.Times(logRig.Star(p11), p10)))
	if !(loop00 < 0.0) {
		return &CycleHazardError{Domain: guardDomainLog, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: loop00}
	}
	return nil
}

func checkLogScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(p00 < 0.0) {
		return &CycleHazardError{Domain: guardDomainLog, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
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
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.Probability}
	}
	if !(p00.WeightedValue-p00.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.WeightedValue}
	}
	if !(0.0 <= p11.Probability && p11.Probability < 1.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11.Probability}
	}
	if !(p11.WeightedValue-p11.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11.WeightedValue}
	}
	if !(0.0 <= p01.Probability) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01.Probability}
	}
	if !(p01.WeightedValue-p01.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01.WeightedValue}
	}
	if !(0.0 <= p10.Probability) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10.Probability}
	}
	if !(p10.WeightedValue-p10.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10.WeightedValue}
	}
	loop00Prob := p00.Probability + p01.Probability*(1.0/(1.0-p11.Probability))*p10.Probability
	if !(loop00Prob < 1.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: loop00Prob}
	}
	return nil
}

func checkExpectationScalarPivot(p0ID graph.NodeID, p00 semiring.ExpectationValue) error {
	if !(0.0 <= p00.Probability && p00.Probability < 1.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.Probability}
	}
	if !(p00.WeightedValue-p00.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00.WeightedValue}
	}
	return nil
}

func checkDivisibilityPivotPair(
	p0ID, p1ID graph.NodeID,
	_, p01, p10, _ uint64,
) error {
	if semiring.WillLCMOverflow(p01, p10) {
		return &IntegerOverflowError{
			Domain:     guardDomainDivisibility,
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
			Domain:     guardDomainDualDivisibility,
			PivotNodes: []graph.NodeID{p0ID, p1ID},
			Left:       p00,
			Right:      loop,
		}
	}
	return nil
}

func checkFiniteDerivative(domain string) func(d float64) error {
	return func(d float64) error {
		if !(d-d == 0.0) {
			return &CycleHazardError{Domain: domain, CycleWeight: d}
		}
		return nil
	}
}

func checkLinearFieldPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 float64,
) error {
	if !(p00-p00 == 0.0) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	if !(p11-p11 == 0.0) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	if !(p01-p01 == 0.0) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p01}
	}
	if !(p10-p10 == 0.0) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: p10}
	}
	// Fundamental Form block F = I_2 - D; Star2x2 eliminates p11 first (requiring |f11| > 0)
	// and never calls Star(p00), so nonsingular indefinite blocks with f00 == 0 are valid.
	f00, f01 := 1.0-p00, -p01
	f10, f11 := -p10, 1.0-p11
	frobSq := f00*f00 + f01*f01 + f10*f10 + f11*f11
	absDet := math.Abs(f00*f11 - f01*f10)
	// Scale-invariant Frobenius condition number (T-01): kappa_F = ||F||_F^2 / |det(F)|.
	if !(frobSq > 0.0) || !(math.Abs(f11) >= linearFieldPivotEps*math.Sqrt(frobSq)) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: []graph.NodeID{p1ID}, CycleWeight: p11}
	}
	kappaF := frobSq / absDet
	if !(kappaF <= linearFieldMaxKappaF) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: kappaF}
	}
	return nil
}

func checkLinearFieldScalarPivot(p0ID graph.NodeID, p00 float64) error {
	if !(p00-p00 == 0.0) || !(math.Abs(1.0-p00) >= linearFieldPivotEps) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: []graph.NodeID{p0ID}, CycleWeight: p00}
	}
	return nil
}

func checkSecondOrderMomentsFinite(p0ID, p1ID graph.NodeID, isPair bool, v semiring.SecondOrderExpectationValue) error {
	if r := v.WeightedFirst(); !(r-r == 0.0) {
		return attachPivotNodes(&CycleHazardError{Domain: guardDomainSecondOrderExpectation, CycleWeight: r}, p0ID, p1ID, isPair)
	}
	if s := v.WeightedSecond(); !(s-s == 0.0) {
		return attachPivotNodes(&CycleHazardError{Domain: guardDomainSecondOrderExpectation, CycleWeight: s}, p0ID, p1ID, isPair)
	}
	if cross := v.WeightedCross(); !(cross-cross == 0.0) {
		return attachPivotNodes(&CycleHazardError{Domain: guardDomainSecondOrderExpectation, CycleWeight: cross}, p0ID, p1ID, isPair)
	}
	return nil
}

func checkSecondOrderExpectationPivotPair(
	p0ID, p1ID graph.NodeID,
	p00, p01, p10, p11 semiring.SecondOrderExpectationValue,
) error {
	if err := checkSumProductPivotPairWithDomain(
		guardDomainSecondOrderExpectation,
		p0ID, p1ID,
		p00.Probability(), p01.Probability(), p10.Probability(), p11.Probability(),
	); err != nil {
		return err
	}
	if err := checkSecondOrderMomentsFinite(p0ID, p1ID, false, p00); err != nil {
		return err
	}
	if err := checkSecondOrderMomentsFinite(p1ID, p0ID, false, p11); err != nil {
		return err
	}
	if err := checkSecondOrderMomentsFinite(p0ID, p1ID, true, p01); err != nil {
		return err
	}
	return checkSecondOrderMomentsFinite(p0ID, p1ID, true, p10)
}

func checkSecondOrderExpectationScalarPivot(p0ID graph.NodeID, p00 semiring.SecondOrderExpectationValue) error {
	if err := checkSumProductScalarPivotWithDomain(guardDomainSecondOrderExpectation, p0ID, p00.Probability()); err != nil {
		return err
	}
	return checkSecondOrderMomentsFinite(p0ID, p0ID, false, p00)
}

func edgeNodes(src, dst graph.NodeID) []graph.NodeID {
	if src == dst {
		return []graph.NodeID{src}
	}
	return []graph.NodeID{src, dst}
}

func checkTropicalMinPlusEdge(src, dst graph.NodeID, w float64) error {
	if !(w > math.Inf(-1)) {
		return &NegativeCycleError{PivotNodes: edgeNodes(src, dst), CycleWeight: w}
	}
	return nil
}

func checkTropicalMaxPlusEdge(src, dst graph.NodeID, w float64) error {
	if !(w < math.Inf(1)) {
		return &CycleHazardError{Domain: guardDomainTropicalMaxPlus, PivotNodes: edgeNodes(src, dst), CycleWeight: w}
	}
	return nil
}

func checkMaxProductEdge(src, dst graph.NodeID, w float64) error {
	if !(0.0 <= w && w <= 1.0) {
		return &CycleHazardError{Domain: guardDomainMaxProduct, PivotNodes: edgeNodes(src, dst), CycleWeight: w}
	}
	return nil
}

func checkSumProductEdge(src, dst graph.NodeID, w float64) error {
	if !(0.0 <= w && w < math.Inf(1)) {
		return &CycleHazardError{Domain: guardDomainSumProduct, PivotNodes: edgeNodes(src, dst), CycleWeight: w}
	}
	return nil
}

func checkLogEdge(src, dst graph.NodeID, w float64) error {
	if !(w <= 0.0) {
		return &CycleHazardError{Domain: guardDomainLog, PivotNodes: edgeNodes(src, dst), CycleWeight: w}
	}
	return nil
}

func checkExpectationEdge(src, dst graph.NodeID, w semiring.ExpectationValue) error {
	if !(0.0 <= w.Probability && w.Probability < math.Inf(1)) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: edgeNodes(src, dst), CycleWeight: w.Probability}
	}
	if !(w.WeightedValue-w.WeightedValue == 0.0) {
		return &CycleHazardError{Domain: guardDomainExpectation, PivotNodes: edgeNodes(src, dst), CycleWeight: w.WeightedValue}
	}
	return nil
}

func checkLinearFieldEdge(src, dst graph.NodeID, w float64) error {
	if !(w-w == 0.0) {
		return &CycleHazardError{Domain: guardDomainLinearField, PivotNodes: edgeNodes(src, dst), CycleWeight: w}
	}
	return nil
}

func checkSecondOrderExpectationEdge(src, dst graph.NodeID, w semiring.SecondOrderExpectationValue) error {
	if p := w.Probability(); !(0.0 <= p && p < math.Inf(1)) {
		return &CycleHazardError{Domain: guardDomainSecondOrderExpectation, PivotNodes: edgeNodes(src, dst), CycleWeight: p}
	}
	return checkSecondOrderMomentsFinite(src, dst, src != dst, w)
}

const guardDomainLexicographicMinPlus = "lexicographic_min_plus"

// LexicographicMinPlusGuard returns a SemiringGuard for Lexicographic[TropicalMinPlus, TropicalMinPlus]
// enforcing non-negative primary cycles AND non-negative secondary cycles whenever the primary
// cycle weight ties at 0.0 (rejecting divergent zero-primary negative-secondary loops such as (0, -1),
// as well as -Inf and NaN edge weights on either component).
func LexicographicMinPlusGuard() SemiringGuard[semiring.Tuple[float64, float64]] {
	return SemiringGuard[semiring.Tuple[float64, float64]]{
		CheckEdge:   checkLexicographicMinPlusEdge,
		CheckPair:   checkLexicographicMinPlusPivotPair,
		CheckScalar: checkLexicographicMinPlusScalarPivot,
	}
}

func checkLexicographicMinPlusEdge(src, dst graph.NodeID, w semiring.Tuple[float64, float64]) error {
	if err := checkTropicalMinPlusEdge(src, dst, w.First); err != nil {
		return err
	}
	return checkTropicalMinPlusEdge(src, dst, w.Second)
}

func checkLexicographicMinPlusScalarPivot(p0ID graph.NodeID, d00 semiring.Tuple[float64, float64]) error {
	if !(d00.First >= 0.0) {
		return &NegativeCycleError{PivotNodes: []graph.NodeID{p0ID}, CycleWeight: d00.First}
	}
	if d00.First == 0.0 && !(d00.Second >= 0.0) {
		return &CycleHazardError{
			Domain:      guardDomainLexicographicMinPlus,
			PivotNodes:  []graph.NodeID{p0ID},
			CycleWeight: d00.Second,
		}
	}
	return nil
}

func checkLexicographicMinPlusPivotPair(
	p0ID, p1ID graph.NodeID,
	d00, d01, d10, d11 semiring.Tuple[float64, float64],
) error {
	if err := checkLexicographicMinPlusScalarPivot(p0ID, d00); err != nil {
		return err
	}
	if err := checkLexicographicMinPlusScalarPivot(p1ID, d11); err != nil {
		return err
	}
	rig := semiring.MustNewLexicographic(semiring.TropicalMinPlus{}, semiring.TropicalMinPlus{})
	loop00 := rig.Plus(d00, rig.Times(d01, rig.Times(rig.Star(d11), d10)))
	if !(loop00.First >= 0.0) {
		return &NegativeCycleError{PivotNodes: []graph.NodeID{p0ID, p1ID}, CycleWeight: loop00.First}
	}
	if loop00.First == 0.0 && !(loop00.Second >= 0.0) {
		return &CycleHazardError{
			Domain:      guardDomainLexicographicMinPlus,
			PivotNodes:  []graph.NodeID{p0ID, p1ID},
			CycleWeight: loop00.Second,
		}
	}
	return nil
}

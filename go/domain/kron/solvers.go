package kron

import (
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Domain metric aliases for Fundamental Form equilibrium networks (M = I - Y).
type (
	// Admittance is the Fundamental Form electrical admittance entry.
	Admittance = float64
	// Stiffness is the Fundamental Form mechanical truss stiffness entry.
	Stiffness = float64
	// Conductance is the Fundamental Form thermal or diffusion conductance entry.
	Conductance = float64
)

// KronCircuitGraph is the electrical network in Fundamental Form (M = I - Y) weighted by Admittance.
type KronCircuitGraph = reducer.Graph[Admittance]

// KronCircuitSolver is the linear-field Schur-complement solver for equivalent boundary Admittance.
type KronCircuitSolver = reducer.Solver[Admittance, semiring.LinearField]

// SpringStiffnessSolver is the linear-field Schur-complement solver for equivalent mechanical truss Stiffness.
type SpringStiffnessSolver = reducer.Solver[Stiffness, semiring.LinearField]

// DiffusionConductanceSolver is the linear-field Schur-complement solver for equivalent thermal or flow Conductance.
type DiffusionConductanceSolver = reducer.Solver[Conductance, semiring.LinearField]

// NewKronCircuitSolver constructs a guarded LinearField solver for Fundamental Form circuits.
func NewKronCircuitSolver() KronCircuitSolver {
	return KronCircuitSolver{Rig: semiring.LinearField{}, Guard: reducer.LinearFieldGuard()}
}

// NewSpringStiffnessSolver constructs a guarded LinearField solver for mechanical stiffness networks.
func NewSpringStiffnessSolver() SpringStiffnessSolver { return NewKronCircuitSolver() }

// NewDiffusionConductanceSolver constructs a guarded LinearField solver for thermal or flow networks.
func NewDiffusionConductanceSolver() DiffusionConductanceSolver { return NewKronCircuitSolver() }

// LineSensitivityGraph is the Fundamental Form circuit carrying Admittance and single-line derivative perturbations.
type LineSensitivityGraph = reducer.Graph[semiring.DualValue[Admittance]]

// LineSensitivitySolver is the dual linear-field solver computing reduced Admittance and d(Y_red)/d(y_target) in one pass.
type LineSensitivitySolver = reducer.Solver[semiring.DualValue[Admittance], semiring.Dual[Admittance]]

// NewLineSensitivitySolver constructs a guarded Dual[LinearField] solver for single-line sensitivity.
func NewLineSensitivitySolver() LineSensitivitySolver {
	return LineSensitivitySolver{
		Rig:   semiring.MustNewDual[Admittance](semiring.LinearField{}),
		Guard: reducer.DualLinearFieldGuard(),
	}
}

// MultiLineSensitivityGraph is the Fundamental Form circuit carrying Admittance and 4 simultaneous line perturbations.
type MultiLineSensitivityGraph = reducer.Graph[semiring.VectorDual4Value[Admittance]]

// MultiLineSensitivitySolver is the 4-channel dual linear-field solver computing sensitivities for 4 lines in one pass.
type MultiLineSensitivitySolver = reducer.Solver[semiring.VectorDual4Value[Admittance], semiring.VectorDual4[Admittance]]

// NewMultiLineSensitivitySolver constructs a guarded VectorDual4[LinearField] solver for 4-line sensitivity.
func NewMultiLineSensitivitySolver() MultiLineSensitivitySolver {
	return MultiLineSensitivitySolver{
		Rig:   semiring.MustNewVectorDual4[Admittance](semiring.LinearField{}),
		Guard: reducer.VectorDual4LinearFieldGuard(),
	}
}

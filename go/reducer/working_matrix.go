package reducer

import (
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// workingMatrix[T] stores the active system matrix in a single contiguous row-major
// []T laid out as [CapturingStates[0..M-1], InternalNodes[0..N-M-1]].
// Internal nodes are eliminated in-place from the tail so CapturingStates stay
// pinned at indices 0..M-1 without per-pass allocations.
type workingMatrix[T any] struct {
	nodes       []graph.NodeID
	stride      int
	activeCount int
	values      []T
}

// newWorkingMatrix allocates a flat square matrix filled with the semiring Zero element.
func newWorkingMatrix[T any](nodes []graph.NodeID, zero T) workingMatrix[T] {
	n := len(nodes)
	values := make([]T, n*n)
	for i := range values {
		values[i] = zero
	}
	return workingMatrix[T]{
		nodes:       nodes,
		stride:      n,
		activeCount: n,
		values:      values,
	}
}

// Get returns the element at (r, c).
func (m *workingMatrix[T]) Get(r, c int) T {
	return m.values[r*m.stride+c]
}

// Set stores val at (r, c).
func (m *workingMatrix[T]) Set(r, c int, val T) {
	m.values[r*m.stride+c] = val
}

// Accumulate applies ⊕ in-place: M[r, c] = M[r, c] ⊕ val.
func (m *workingMatrix[T]) Accumulate(r, c int, val T, s semiring.Semiring[T]) {
	idx := r*m.stride + c
	m.values[idx] = s.Plus(m.values[idx], val)
}

// Reset clears the buffer back to zero and restores activeCount without reallocating the backing slice.
func (m *workingMatrix[T]) Reset(zero T) {
	for i := range m.values {
		m.values[i] = zero
	}
	m.activeCount = m.stride
}

// projectOntoCapturingStates copies the top-left M×M block aligned to capturingStates.
func projectOntoCapturingStates[T any](
	matrix workingMatrix[T],
	capturingStates graph.CapturingStates,
) [][]T {
	size := len(capturingStates)
	projected := make([][]T, size)
	for i := range size {
		projected[i] = make([]T, size)
		copy(projected[i], matrix.values[i*matrix.stride:i*matrix.stride+size])
	}
	return projected
}

// eliminateSemiringPivotPairInPlace eliminates the trailing 2×2 internal block
// (p0, p1) in-place using semiring.Star2x2:
//
//	S = A ⊕ (B ⊗ D* ⊗ C)
//
// Callers are responsible for domain-specific conditioning or cycle checks before invoking.
func eliminateSemiringPivotPairInPlace[T any](
	matrix *workingMatrix[T],
	s semiring.Semiring[T],
	isZero func(T) bool,
) {
	p0 := matrix.activeCount - 2
	p1 := matrix.activeCount - 1
	stride := matrix.stride
	vals := matrix.values

	d00 := vals[p0*stride+p0]
	d01 := vals[p0*stride+p1]
	d10 := vals[p1*stride+p0]
	d11 := vals[p1*stride+p1]

	s00, s01, s10, s11 := semiring.Star2x2(s, d00, d01, d10, d11)

	nextActive := p0
	rowP0 := vals[p0*stride : p0*stride+nextActive]
	rowP1 := vals[p1*stride : p1*stride+nextActive]

	for row := range nextActive {
		rowOffset := row * stride
		b0 := vals[rowOffset+p0]
		b1 := vals[rowOffset+p1]
		if isZero(b0) && isZero(b1) {
			continue
		}
		via0 := s.Plus(s.Times(b0, s00), s.Times(b1, s10))
		via1 := s.Plus(s.Times(b0, s01), s.Times(b1, s11))
		destRow := vals[rowOffset : rowOffset+nextActive]
		for col := range nextActive {
			candidate := s.Plus(s.Times(via0, rowP0[col]), s.Times(via1, rowP1[col]))
			destRow[col] = s.Plus(destRow[col], candidate)
		}
	}

	matrix.activeCount = nextActive
}

// eliminateSemiringScalarPivotInPlace eliminates the trailing 1×1 internal pivot p0
// in-place using scalar Kleene closure:
//
//	M'[i, j] = M[i, j] ⊕ (M[i, p0] ⊗ M[p0, p0]* ⊗ M[p0, j])
func eliminateSemiringScalarPivotInPlace[T any](
	matrix *workingMatrix[T],
	s semiring.Semiring[T],
	isZero func(T) bool,
) {
	p0 := matrix.activeCount - 1
	stride := matrix.stride
	vals := matrix.values

	dStar := s.Star(vals[p0*stride+p0])
	rowP0 := vals[p0*stride : p0*stride+p0]

	for row := range p0 {
		rowOffset := row * stride
		b0 := vals[rowOffset+p0]
		if isZero(b0) {
			continue
		}
		via0 := s.Times(b0, dStar)
		destRow := vals[rowOffset : rowOffset+p0]
		for col := range p0 {
			destRow[col] = s.Plus(destRow[col], s.Times(via0, rowP0[col]))
		}
	}

	matrix.activeCount = p0
}

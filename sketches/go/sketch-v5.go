// Package main implements a fully generic, arbitrary-dimension matrix elimination solver
// using 2x2 Schur complements, mandatory Capturing States, and MapReduce key-value abstractions in Go.
//
// Theoretical & Architectural Foundation:
// Any arbitrary N x N partitioned matrix M = [[A, B], [C, D]] can be reduced to a smaller
// target boundary space (M x M) via Schur's complement: S = A - B * (D^-1) * C
// (or in semiring algebra: S = A \oplus (B \otimes D* \otimes C)).
//
// In Version 5, capturingStates []int is a MANDATORY architectural parameter passed by the system designer.
// Internal nodes are isolated as (allNodes - capturingStates) and eliminated pair-wise with O(1) determinant checks.
package main

import (
	"fmt"
	"math"
)

// -----------------------------------------------------------------------------
// 1. Generic System Matrix & Structural Types
// -----------------------------------------------------------------------------

// SystemMatrix represents an N x M dense matrix with programmer-friendly attributes.
type SystemMatrix struct {
	RowCount int
	ColCount int
	Elements [][]float64
}

// NewSystemMatrix initializes a zero-filled SystemMatrix.
func NewSystemMatrix(rows, cols int) *SystemMatrix {
	data := make([][]float64, rows)
	for i := range data {
		data[i] = make([]float64, cols)
	}
	return &SystemMatrix{RowCount: rows, ColCount: cols, Elements: data}
}

// Print formatted matrix values.
func (m *SystemMatrix) Print(label string) {
	fmt.Printf("--- %s (%dx%d) ---\n", label, m.RowCount, m.ColCount)
	for i := 0; i < m.RowCount; i++ {
		fmt.Printf("[ ")
		for j := 0; j < m.ColCount; j++ {
			fmt.Printf("%8.3f ", m.Elements[i][j])
		}
		fmt.Printf("]\n")
	}
	fmt.Println()
}

// -----------------------------------------------------------------------------
// 2. O(1) Closed-Form 2x2 Block Inversion with Operational Guardrails
// -----------------------------------------------------------------------------

// Invert2x2WithGuardrail computes the exact scalar inverse of a 2x2 pivot block
// after evaluating the determinant condition (|ad - bc| > epsilon).
func Invert2x2WithGuardrail(pivotBlock *SystemMatrix, epsilon float64) (*SystemMatrix, error) {
	if pivotBlock.RowCount != 2 || pivotBlock.ColCount != 2 {
		return nil, fmt.Errorf("pivot block must be 2x2, got %dx%d", pivotBlock.RowCount, pivotBlock.ColCount)
	}
	p00, p01 := pivotBlock.Elements[0][0], pivotBlock.Elements[0][1]
	p10, p11 := pivotBlock.Elements[1][0], pivotBlock.Elements[1][1]

	det := p00*p11 - p01*p10
	if math.Abs(det) < epsilon {
		return nil, fmt.Errorf("ill-conditioned pivot block (det = %e < %e)", det, epsilon)
	}

	inv := NewSystemMatrix(2, 2)
	inv.Elements[0][0] = p11 / det
	inv.Elements[0][1] = -p01 / det
	inv.Elements[1][0] = -p10 / det
	inv.Elements[1][1] = p00 / det
	return inv, nil
}

// -----------------------------------------------------------------------------
// 3. MapReduce Abstraction for Schur Complement Elimination
// -----------------------------------------------------------------------------

type MapKey struct {
	RowIdx int
	ColIdx int
}

type ValueType int

const (
	ValBase ValueType = iota
	ValSchurUpdate
)

type MapValue struct {
	Type  ValueType
	Value float64
}

// MapReduceEliminatePair performs one distributed elimination step on matrix M of size K x K,
// eliminating specified 2 pivot indices (p1, p2) to yield a (K-2) x (K-2) reduced matrix S.
func MapReduceEliminatePair(M *SystemMatrix, p1, p2 int) (*SystemMatrix, error) {
	if M.RowCount != M.ColCount {
		return nil, fmt.Errorf("matrix must be square, got %dx%d", M.RowCount, M.ColCount)
	}
	K := M.RowCount
	if K <= 2 {
		return nil, fmt.Errorf("matrix dimension must be > 2 to eliminate a 2x2 pivot pair")
	}

	remaining := make([]int, 0, K-2)
	for i := 0; i < K; i++ {
		if i != p1 && i != p2 {
			remaining = append(remaining, i)
		}
	}
	remLen := len(remaining)

	pivotBlock := NewSystemMatrix(2, 2)
	pivotBlock.Elements[0][0] = M.Elements[p1][p1]
	pivotBlock.Elements[0][1] = M.Elements[p1][p2]
	pivotBlock.Elements[1][0] = M.Elements[p2][p1]
	pivotBlock.Elements[1][1] = M.Elements[p2][p2]

	invD, err := Invert2x2WithGuardrail(pivotBlock, 1e-9)
	if err != nil {
		return nil, fmt.Errorf("failed 2x2 pivot inversion at (%d, %d): %w", p1, p2, err)
	}

	shuffleChannel := make(map[MapKey][]MapValue)
	pivots := []int{p1, p2}

	for iIdx, r := range remaining {
		for jIdx, c := range remaining {
			key := MapKey{RowIdx: iIdx, ColIdx: jIdx}
			shuffleChannel[key] = append(shuffleChannel[key], MapValue{
				Type:  ValBase,
				Value: M.Elements[r][c],
			})
		}
	}

	for iIdx, r := range remaining {
		for jIdx, c := range remaining {
			var schurSum float64
			for k := 0; k < 2; k++ {
				for m := 0; m < 2; m++ {
					bVal := M.Elements[r][pivots[k]]
					cVal := M.Elements[pivots[m]][c]
					dInvVal := invD.Elements[k][m]
					schurSum += bVal * dInvVal * cVal
				}
			}
			key := MapKey{RowIdx: iIdx, ColIdx: jIdx}
			shuffleChannel[key] = append(shuffleChannel[key], MapValue{
				Type:  ValSchurUpdate,
				Value: schurSum,
			})
		}
	}

	S := NewSystemMatrix(remLen, remLen)
	for key, values := range shuffleChannel {
		var baseVal float64
		var schurUpdate float64

		for _, v := range values {
			if v.Type == ValBase {
				baseVal = v.Value
			} else if v.Type == ValSchurUpdate {
				schurUpdate += v.Value
			}
		}
		S.Elements[key.RowIdx][key.ColIdx] = baseVal - schurUpdate
	}

	return S, nil
}

// CascadeSolveCapturingStates iteratively eliminates internal nodes until only capturingStates remain.
// capturingStates MUST be passed as an explicit slice of boundary node indices.
func CascadeSolveCapturingStates(M *SystemMatrix, allNodes []int, capturingStates []int) (*SystemMatrix, error) {
	if len(capturingStates) == 0 {
		return nil, fmt.Errorf("capturingStates slice cannot be empty; system designer must specify boundary nodes")
	}

	capturingSet := make(map[int]bool)
	for _, c := range capturingStates {
		capturingSet[c] = true
	}

	// Isolate internal eliminable nodes
	eliminable := make([]int, 0)
	for _, n := range allNodes {
		if !capturingSet[n] {
			eliminable = append(eliminable, n)
		}
	}

	curr := M
	// Eliminate pairs from the internal set
	for len(eliminable) >= 2 {
		p1 := eliminable[len(eliminable)-2]
		p2 := eliminable[len(eliminable)-1]
		eliminable = eliminable[:len(eliminable)-2]

		nextM, err := MapReduceEliminatePair(curr, p1, p2)
		if err != nil {
			return nil, fmt.Errorf("cascade failure at pivot pair (%d, %d): %w", p1, p2, err)
		}
		curr = nextM
	}

	return curr, nil
}

func main() {
	fmt.Println("=================================================================")
	fmt.Println(" GENERIC SCHUR SOLVER (GOLANG v5 - MANDATORY CAPTURING STATES)   ")
	fmt.Println("=================================================================")

	N := 7
	capturing := []int{0, 1, 2, 3, 4} // Explicitly defined boundary capturing states
	allNodes := []int{0, 1, 2, 3, 4, 5, 6}

	M := NewSystemMatrix(N, N)
	for i := 0; i < N; i++ {
		for j := 0; j < N; j++ {
			if i == j {
				M.Elements[i][j] = float64(i+1) * 3.0
			} else {
				M.Elements[i][j] = float64(i-j) * 0.4
			}
		}
	}
	M.Print("Original 7x7 System Matrix")

	S, err := CascadeSolveCapturingStates(M, allNodes, capturing)
	if err != nil {
		fmt.Printf("Solver error: %v\n", err)
		return
	}
	S.Print(fmt.Sprintf("Reduced %dx%d System Matrix (Retained Capturing States: %v)", S.RowCount, S.ColCount, capturing))

	fmt.Println("=================================================================")
	fmt.Println(" GOLANG V5 CAPTURING STATES SOLVER EXECUTED SUCCESSFULLY         ")
	fmt.Println("=================================================================")
}

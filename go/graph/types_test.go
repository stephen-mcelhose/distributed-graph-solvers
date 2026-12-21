package graph

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOperatorFamily_IsValid(t *testing.T) {
	type testCase struct {
		name   string
		family OperatorFamily
		want   bool
	}

	testCases := []testCase{
		{name: "equilibrium is valid", family: OperatorFamilyEquilibrium, want: true},
		{name: "markov transition is valid", family: OperatorFamilyMarkovTransition, want: true},
		{name: "acyclic path is valid", family: OperatorFamilyAcyclicPath, want: true},
		{name: "empty family is invalid", family: "", want: false},
		{name: "unknown family is invalid", family: "tropical", want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.family.IsValid())
		})
	}
}

func TestStorageMode_IsValid(t *testing.T) {
	type testCase struct {
		name string
		mode StorageMode
		want bool
	}

	testCases := []testCase{
		{name: "sparse is valid", mode: StorageModeSparse, want: true},
		{name: "dense is valid", mode: StorageModeDense, want: true},
		{name: "empty mode is invalid", mode: "", want: false},
		{name: "unknown mode is invalid", mode: "csr", want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.mode.IsValid())
		})
	}
}

func TestBoundaryOperator_At(t *testing.T) {
	operator := BoundaryOperator{
		CapturingStates: CapturingStates{5, 1},
		Values: [][]float64{
			{3.5, -0.5},
			{-0.5, 4.0},
		},
	}

	type testCase struct {
		name       string
		sourceNode NodeID
		targetNode NodeID
		wantValue  float64
		wantFound  bool
	}

	testCases := []testCase{
		{name: "returns exact value for (5, 1)", sourceNode: 5, targetNode: 1, wantValue: -0.5, wantFound: true},
		{name: "returns exact diagonal for (1, 1)", sourceNode: 1, targetNode: 1, wantValue: 4.0, wantFound: true},
		{name: "returns miss for unknown source node", sourceNode: 99, targetNode: 1, wantFound: false},
		{name: "returns miss for unknown target node", sourceNode: 5, targetNode: 99, wantFound: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := operator.At(tc.sourceNode, tc.targetNode)
			require.Equal(t, tc.wantFound, ok)
			require.Equal(t, tc.wantValue, got)
		})
	}
}

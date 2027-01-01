package semiring_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func TestNewProduct(t *testing.T) {
	type testCase struct {
		name          string
		semiringA     semiring.Semiring[float64]
		semiringB     semiring.Semiring[bool]
		wantErr       error
		wantErrSubstr string
	}

	testCases := []testCase{
		{
			name:          "MUST error when SemiringA is nil",
			semiringA:     nil,
			semiringB:     semiring.Boolean{},
			wantErr:       semiring.ErrNilBaseSemiring,
			wantErrSubstr: "SemiringA",
		},
		{
			name:          "MUST error when SemiringB is nil",
			semiringA:     semiring.TropicalMinPlus{},
			semiringB:     nil,
			wantErr:       semiring.ErrNilBaseSemiring,
			wantErrSubstr: "SemiringB",
		},
		{
			name:          "MUST error when both SemiringA and SemiringB are nil",
			semiringA:     nil,
			semiringB:     nil,
			wantErr:       semiring.ErrNilBaseSemiring,
			wantErrSubstr: "SemiringA",
		},
		{
			name:      "MUST construct valid Product when both bases are non-nil",
			semiringA: semiring.TropicalMinPlus{},
			semiringB: semiring.Boolean{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rig, err := semiring.NewProduct(tc.semiringA, tc.semiringB)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.ErrorContains(t, err, tc.wantErrSubstr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, semiring.Tuple[float64, bool]{First: 0, Second: true}, rig.One())
			require.Equal(t,
				semiring.Tuple[float64, bool]{First: 5, Second: true},
				rig.Times(
					semiring.Tuple[float64, bool]{First: 2, Second: true},
					semiring.Tuple[float64, bool]{First: 3, Second: true},
				),
			)
		})
	}
}

func TestMustNewProduct(t *testing.T) {
	type testCase struct {
		name      string
		semiringA semiring.Semiring[float64]
		semiringB semiring.Semiring[bool]
		wantPanic string
	}

	testCases := []testCase{
		{
			name:      "MUST panic with constructor name when SemiringA is nil",
			semiringA: nil,
			semiringB: semiring.Boolean{},
			wantPanic: "MustNewProduct",
		},
		{
			name:      "MUST panic with constructor name when SemiringB is nil",
			semiringA: semiring.TropicalMinPlus{},
			semiringB: nil,
			wantPanic: "MustNewProduct",
		},
		{
			name:      "MUST NOT panic when both bases are non-nil",
			semiringA: semiring.TropicalMinPlus{},
			semiringB: semiring.Boolean{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.wantPanic != "" {
				assertPanicContains(t, tc.wantPanic, func() {
					_ = semiring.MustNewProduct(tc.semiringA, tc.semiringB)
				})
				return
			}
			rig := semiring.MustNewProduct(tc.semiringA, tc.semiringB)
			require.Equal(t, semiring.Tuple[float64, bool]{First: 0, Second: true}, rig.One())
		})
	}
}

func TestNewLexicographic(t *testing.T) {
	type testCase struct {
		name          string
		semiringA     semiring.Semiring[float64]
		semiringB     semiring.Semiring[float64]
		wantErr       error
		wantErrSubstr string
	}

	testCases := []testCase{
		{
			name:          "MUST error when SemiringA is nil",
			semiringA:     nil,
			semiringB:     semiring.TropicalMinPlus{},
			wantErr:       semiring.ErrNilBaseSemiring,
			wantErrSubstr: "SemiringA",
		},
		{
			name:          "MUST error when SemiringB is nil",
			semiringA:     semiring.TropicalMinPlus{},
			semiringB:     nil,
			wantErr:       semiring.ErrNilBaseSemiring,
			wantErrSubstr: "SemiringB",
		},
		{
			name:          "MUST error when both SemiringA and SemiringB are nil",
			semiringA:     nil,
			semiringB:     nil,
			wantErr:       semiring.ErrNilBaseSemiring,
			wantErrSubstr: "SemiringA",
		},
		{
			name:      "MUST construct valid Lexicographic when both bases are non-nil",
			semiringA: semiring.TropicalMinPlus{},
			semiringB: semiring.TropicalMinPlus{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rig, err := semiring.NewLexicographic(tc.semiringA, tc.semiringB)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.ErrorContains(t, err, tc.wantErrSubstr)
				return
			}
			require.NoError(t, err)
			require.Equal(t,
				semiring.Tuple[float64, float64]{First: 5, Second: 1},
				rig.Plus(
					semiring.Tuple[float64, float64]{First: 5, Second: 2},
					semiring.Tuple[float64, float64]{First: 5, Second: 1},
				),
			)
		})
	}
}

func TestMustNewLexicographic(t *testing.T) {
	type testCase struct {
		name      string
		semiringA semiring.Semiring[float64]
		semiringB semiring.Semiring[float64]
		wantPanic string
	}

	testCases := []testCase{
		{
			name:      "MUST panic with constructor name when SemiringA is nil",
			semiringA: nil,
			semiringB: semiring.TropicalMinPlus{},
			wantPanic: "MustNewLexicographic",
		},
		{
			name:      "MUST panic with constructor name when SemiringB is nil",
			semiringA: semiring.TropicalMinPlus{},
			semiringB: nil,
			wantPanic: "MustNewLexicographic",
		},
		{
			name:      "MUST NOT panic when both bases are non-nil",
			semiringA: semiring.TropicalMinPlus{},
			semiringB: semiring.TropicalMinPlus{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.wantPanic != "" {
				assertPanicContains(t, tc.wantPanic, func() {
					_ = semiring.MustNewLexicographic(tc.semiringA, tc.semiringB)
				})
				return
			}
			rig := semiring.MustNewLexicographic(tc.semiringA, tc.semiringB)
			require.Equal(t, semiring.Tuple[float64, float64]{First: 0, Second: 0}, rig.One())
		})
	}
}

func TestNewDual(t *testing.T) {
	type testCase struct {
		name    string
		base    semiring.Semiring[float64]
		wantErr error
	}

	testCases := []testCase{
		{
			name:    "MUST error when Base is nil",
			base:    nil,
			wantErr: semiring.ErrNilBaseSemiring,
		},
		{
			name: "MUST construct valid Dual when Base is non-nil",
			base: semiring.SumProduct{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rig, err := semiring.NewDual(tc.base)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, semiring.DualValue[float64]{Primary: 1, Derivative: 0}, rig.One())
		})
	}

	t.Run("nested Dual construction", func(t *testing.T) {
		nested, err := semiring.NewDual(semiring.MustNewDual(semiring.SumProduct{}))
		require.NoError(t, err)
		require.Equal(t, float64(1), nested.One().Primary.Primary)
	})

	t.Run("MUST reject nested zero-value combinator base", func(t *testing.T) {
		_, err := semiring.NewDual(semiring.Dual[float64]{})
		require.ErrorIs(t, err, semiring.ErrNilBaseSemiring)

		_, err = semiring.NewProduct(semiring.Lexicographic[float64, float64]{}, semiring.Boolean{})
		require.ErrorIs(t, err, semiring.ErrNilBaseSemiring)
	})
}

func TestMustNewDual(t *testing.T) {
	type testCase struct {
		name      string
		base      semiring.Semiring[float64]
		wantPanic string
	}

	testCases := []testCase{
		{
			name:      "MUST panic with constructor name when Base is nil",
			base:      nil,
			wantPanic: "MustNewDual",
		},
		{
			name: "MUST NOT panic when Base is non-nil",
			base: semiring.LinearField{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.wantPanic != "" {
				assertPanicContains(t, tc.wantPanic, func() {
					_ = semiring.MustNewDual(tc.base)
				})
				return
			}
			rig := semiring.MustNewDual(tc.base)
			require.Equal(t, semiring.DualValue[float64]{Primary: 1, Derivative: 0}, rig.One())
		})
	}
}

func TestNewVectorDual4(t *testing.T) {
	type testCase struct {
		name    string
		base    semiring.Semiring[float64]
		wantErr error
	}

	testCases := []testCase{
		{
			name:    "MUST error when Base is nil",
			base:    nil,
			wantErr: semiring.ErrNilBaseSemiring,
		},
		{
			name: "MUST construct valid VectorDual4 when Base is non-nil",
			base: semiring.SumProduct{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rig, err := semiring.NewVectorDual4(tc.base)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, float64(1), rig.One().Primary)
		})
	}
}

func TestMustNewVectorDual4(t *testing.T) {
	type testCase struct {
		name      string
		base      semiring.Semiring[float64]
		wantPanic string
	}

	testCases := []testCase{
		{
			name:      "MUST panic with constructor name when Base is nil",
			base:      nil,
			wantPanic: "MustNewVectorDual4",
		},
		{
			name: "MUST NOT panic when Base is non-nil",
			base: semiring.SumProduct{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.wantPanic != "" {
				assertPanicContains(t, tc.wantPanic, func() {
					_ = semiring.MustNewVectorDual4(tc.base)
				})
				return
			}
			rig := semiring.MustNewVectorDual4(tc.base)
			require.Equal(t, float64(1), rig.One().Primary)
		})
	}
}

func assertPanicContains(t *testing.T, wantSubstr string, fn func()) {
	t.Helper()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		fn()
	}()
	require.NotNil(t, recovered, "expected panic containing %q", wantSubstr)
	require.Contains(t, fmt.Sprint(recovered), wantSubstr)
}

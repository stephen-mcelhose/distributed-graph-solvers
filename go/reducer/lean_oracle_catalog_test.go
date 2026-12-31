package reducer_test

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func assertRationalClose(rt *rapid.T, want, got float64, msg string, args ...any) {
	rt.Helper()
	tol := math.Max(1e-8, 1e-8*math.Abs(want))
	require.InDeltaf(rt, want, got, tol, msg, args...)
}

func requireMatrixShape[A, B any](rt *rapid.T, resp [][]A, got [][]B, m int) {
	rt.Helper()
	require.Len(rt, resp, m)
	require.Len(rt, got, m)
	for i := range m {
		require.Len(rt, resp[i], m)
		require.Len(rt, got[i], m)
	}
}

func makeCaps(m int) graph.CapturingStates {
	caps := make(graph.CapturingStates, m)
	for i := range m {
		caps[i] = graph.NodeID(i + 1)
	}
	return caps
}

// TestLeanOracle_CatalogDifferentialParity extends exact Lean 4 differential testing
// (`formal/DGS/Oracle.lean`) across all 13 remaining exact-rational, lattice, natural,
// token-sequence, and combinator star-semirings in `formal/DGS/SemiringCatalog.lean`.
func TestLeanOracle_CatalogDifferentialParity(t *testing.T) {
	bin := resolveLeanOracleBinary(t)
	ctx := t.Context()

	t.Run("TropicalMaxPlus_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[float64]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						num := rapid.Int64Range(-20, 0).Draw(rt, "num")
						goEdges = append(goEdges, reducer.SemiringEdge[float64]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: float64(num) / 4.0,
						})
						leanEdges = append(leanEdges, leanOracleEdge{Source: u, Target: v, Num: num, Den: 4})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.TropicalMaxPlus{},
				reducer.SemiringGraph[float64]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.TropicalMaxPlusGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "tropical_max_plus", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]json.RawMessage `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					var s string
					if err := json.Unmarshal(resp.Values[i][j], &s); err == nil && s == "-inf" {
						require.True(rt, math.IsInf(res.Values[i][j], -1), "expected -Inf at (%d,%d)", i, j)
					} else {
						var q leanRational
						require.NoError(rt, decodeJSONWithNumbers(resp.Values[i][j], &q))
						assertRationalClose(rt, q.toFloat64(rt), res.Values[i][j], "mismatch at (%d,%d)", i, j)
					}
				}
			}
		})
	})

	t.Run("Bottleneck_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[float64]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						num := rapid.Int64Range(0, 40).Draw(rt, "num")
						goEdges = append(goEdges, reducer.SemiringEdge[float64]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: float64(num) / 4.0,
						})
						leanEdges = append(leanEdges, leanOracleEdge{Source: u, Target: v, Num: num, Den: 4})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.Bottleneck{},
				reducer.SemiringGraph[float64]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.SemiringGuard[float64]{},
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "bottleneck", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]json.RawMessage `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					var s string
					if err := json.Unmarshal(resp.Values[i][j], &s); err == nil && s == "inf" {
						require.True(rt, math.IsInf(res.Values[i][j], 1), "expected +Inf at (%d,%d)", i, j)
					} else {
						var q leanRational
						require.NoError(rt, decodeJSONWithNumbers(resp.Values[i][j], &q))
						assertRationalClose(rt, q.toFloat64(rt), res.Values[i][j], "mismatch at (%d,%d)", i, j)
					}
				}
			}
		})
	})

	t.Run("MaxProduct_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[float64]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						num := rapid.Int64Range(0, 8).Draw(rt, "num")
						goEdges = append(goEdges, reducer.SemiringEdge[float64]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: float64(num) / 8.0,
						})
						leanEdges = append(leanEdges, leanOracleEdge{Source: u, Target: v, Num: num, Den: 8})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.MaxProduct{},
				reducer.SemiringGraph[float64]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.MaxProductGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "max_product", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]leanRational `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					assertRationalClose(rt, resp.Values[i][j].toFloat64(rt), res.Values[i][j], "mismatch at (%d,%d)", i, j)
				}
			}
		})
	})

	t.Run("SumProduct_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 3).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[float64]
			var leanEdges []leanOracleEdge
			for u := range n {
				rowNums := make([]int64, n)
				rowSum := int64(0)
				for v := range n {
					w := rapid.Int64Range(0, 3).Draw(rt, "w")
					rowNums[v] = w
					rowSum += w
				}
				den := rowSum + 4
				for v := range n {
					if rowNums[v] > 0 {
						goEdges = append(goEdges, reducer.SemiringEdge[float64]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: float64(rowNums[v]) / float64(den),
						})
						leanEdges = append(leanEdges, leanOracleEdge{Source: u, Target: v, Num: rowNums[v], Den: den})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.SumProduct{},
				reducer.SemiringGraph[float64]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.SumProductGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "sum_product", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]leanRational `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					assertRationalClose(rt, resp.Values[i][j].toFloat64(rt), res.Values[i][j], "mismatch at (%d,%d)", i, j)
				}
			}
		})
	})

	t.Run("Divisibility_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[uint64]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						// Small positive periods keep all intermediate LCMs well below math.MaxUint64.
						w := rapid.Int64Range(1, 12).Draw(rt, "period")
						goEdges = append(goEdges, reducer.SemiringEdge[uint64]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: uint64(w),
						})
						leanEdges = append(leanEdges, leanOracleEdge{Source: u, Target: v, Num: w, Den: 1})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.Divisibility{},
				reducer.SemiringGraph[uint64]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.DivisibilityGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "divisibility", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]uint64 `json:"values"`
			}
			require.NoError(rt, json.Unmarshal(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			require.Equal(rt, resp.Values, res.Values)
		})
	})

	t.Run("DualDivisibility_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[uint64]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						w := rapid.Int64Range(0, 12).Draw(rt, "divisor")
						goEdges = append(goEdges, reducer.SemiringEdge[uint64]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: uint64(w),
						})
						leanEdges = append(leanEdges, leanOracleEdge{Source: u, Target: v, Num: w, Den: 1})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.DualDivisibility{},
				reducer.SemiringGraph[uint64]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.DualDivisibilityGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "dual_divisibility", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]uint64 `json:"values"`
			}
			require.NoError(rt, json.Unmarshal(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			require.Equal(rt, resp.Values, res.Values)
		})
	})

	t.Run("ShortLex_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[string]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						tok := rapid.Int64Range(0, 300).Draw(rt, "tok")
						goEdges = append(goEdges, reducer.SemiringEdge[string]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: semiring.EncodeShortLexToken(tok),
						})
						leanEdges = append(leanEdges, leanOracleEdge{Source: u, Target: v, Tokens: []int64{tok}})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.ShortLex{},
				reducer.SemiringGraph[string]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.SemiringGuard[string]{},
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "shortlex", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]json.RawMessage `json:"values"`
			}
			require.NoError(rt, json.Unmarshal(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					var s string
					if err := json.Unmarshal(resp.Values[i][j], &s); err == nil && s == "unreachable" {
						require.Equal(rt, semiring.ShortLex{}.Zero(), res.Values[i][j], "expected unreachable at (%d,%d)", i, j)
					} else {
						var wantToks []int64
						require.NoError(rt, json.Unmarshal(resp.Values[i][j], &wantToks))
						gotToks, decErr := semiring.DecodeShortLexTokens(res.Values[i][j])
						require.NoError(rt, decErr)
						if len(wantToks) == 0 {
							require.Empty(rt, gotToks)
						} else {
							require.Equal(rt, wantToks, gotToks, "mismatch at (%d,%d)", i, j)
						}
					}
				}
			}
		})
	})

	t.Run("Expectation_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 3).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[semiring.ExpectationValue]
			var leanEdges []leanOracleEdge
			for u := range n {
				rowNums := make([]int64, n)
				rowSum := int64(0)
				for v := range n {
					w := rapid.Int64Range(0, 3).Draw(rt, "p")
					rowNums[v] = w
					rowSum += w
				}
				den := rowSum + 4
				for v := range n {
					if rowNums[v] > 0 {
						cost := rapid.Int64Range(-4, 8).Draw(rt, "cost")
						p := float64(rowNums[v]) / float64(den)
						vWeighted := p * (float64(cost) / 2.0)
						goEdges = append(goEdges, reducer.SemiringEdge[semiring.ExpectationValue]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: semiring.ExpectationValue{Probability: p, WeightedValue: vWeighted},
						})
						leanEdges = append(leanEdges, leanOracleEdge{
							Source: u, Target: v,
							Num: rowNums[v], Den: den,
							Num2: rowNums[v] * cost, Den2: den * 2,
						})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.Expectation{},
				reducer.SemiringGraph[semiring.ExpectationValue]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.ExpectationGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "expectation", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]struct {
					P leanRational `json:"p"`
					V leanRational `json:"v"`
				} `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					assertRationalClose(rt, resp.Values[i][j].P.toFloat64(rt), res.Values[i][j].Probability, "p mismatch at (%d,%d)", i, j)
					assertRationalClose(rt, resp.Values[i][j].V.toFloat64(rt), res.Values[i][j].WeightedValue, "v mismatch at (%d,%d)", i, j)
				}
			}
		})
	})

	t.Run("SecondOrderExpectation_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 3).Draw(rt, "m")
			k := rapid.IntRange(1, 3).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]
			var leanEdges []leanOracleEdge
			for u := range n {
				rowNums := make([]int64, n)
				rowSum := int64(0)
				for v := range n {
					w := rapid.Int64Range(0, 3).Draw(rt, "p")
					rowNums[v] = w
					rowSum += w
				}
				den := rowSum + 5
				for v := range n {
					if rowNums[v] > 0 {
						f1 := rapid.Int64Range(-3, 5).Draw(rt, "f1")
						f2 := rapid.Int64Range(-3, 5).Draw(rt, "f2")
						p := float64(rowNums[v]) / float64(den)
						goEdges = append(goEdges, reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: semiring.NewSecondOrderEdge(p, float64(f1)/2.0, float64(f2)/2.0),
						})
						leanEdges = append(leanEdges, leanOracleEdge{
							Source: u, Target: v,
							Nums: []int64{rowNums[v], rowNums[v] * f1, rowNums[v] * f2, rowNums[v] * f1 * f2},
							Dens: []int64{den, den * 2, den * 2, den * 4},
						})
					}
				}
			}

			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, semiring.SecondOrderExpectation{},
				reducer.SemiringGraph[semiring.SecondOrderExpectationValue]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.SecondOrderExpectationGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "second_order_expectation", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]struct {
					P leanRational `json:"p"`
					R leanRational `json:"r"`
					S leanRational `json:"s"`
					T leanRational `json:"t"`
				} `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					got := res.Values[i][j]
					assertRationalClose(rt, resp.Values[i][j].P.toFloat64(rt), got.Probability(), "p mismatch at (%d,%d)", i, j)
					assertRationalClose(rt, resp.Values[i][j].R.toFloat64(rt), got.WeightedFirst(), "r mismatch at (%d,%d)", i, j)
					assertRationalClose(rt, resp.Values[i][j].S.toFloat64(rt), got.WeightedSecond(), "s mismatch at (%d,%d)", i, j)
					assertRationalClose(rt, resp.Values[i][j].T.toFloat64(rt), got.WeightedCross(), "t mismatch at (%d,%d)", i, j)
				}
			}
		})
	})

	t.Run("DualLinearField_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 3).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[semiring.DualValue[float64]]
			var leanEdges []leanOracleEdge
			for u := range n {
				rowNums := make([]int64, n)
				rowAbs := int64(0)
				for v := range n {
					w := rapid.Int64Range(-2, 2).Draw(rt, "w")
					rowNums[v] = w
					if w < 0 {
						rowAbs -= w
					} else {
						rowAbs += w
					}
				}
				den := rowAbs + 4
				for v := range n {
					d := rapid.Int64Range(-3, 3).Draw(rt, "d")
					if rowNums[v] != 0 || d != 0 {
						goEdges = append(goEdges, reducer.SemiringEdge[semiring.DualValue[float64]]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: semiring.DualValue[float64]{
								Primary:    float64(rowNums[v]) / float64(den),
								Derivative: float64(d) / 4.0,
							},
						})
						leanEdges = append(leanEdges, leanOracleEdge{
							Source: u, Target: v,
							Num: rowNums[v], Den: den,
							Num2: d, Den2: 4,
						})
					}
				}
			}

			rig := semiring.Dual[float64]{Base: semiring.LinearField{}}
			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, rig,
				reducer.SemiringGraph[semiring.DualValue[float64]]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.DualLinearFieldGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "dual", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]struct {
					Primary leanRational `json:"primary"`
					Deriv   leanRational `json:"deriv"`
				} `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					assertRationalClose(rt, resp.Values[i][j].Primary.toFloat64(rt), res.Values[i][j].Primary, "primary mismatch at (%d,%d)", i, j)
					assertRationalClose(rt, resp.Values[i][j].Deriv.toFloat64(rt), res.Values[i][j].Derivative, "deriv mismatch at (%d,%d)", i, j)
				}
			}
		})
	})

	t.Run("VectorDual4LinearField_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 3).Draw(rt, "m")
			k := rapid.IntRange(1, 3).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[semiring.VectorDual4Value[float64]]
			var leanEdges []leanOracleEdge
			for u := range n {
				rowNums := make([]int64, n)
				rowAbs := int64(0)
				for v := range n {
					w := rapid.Int64Range(-2, 2).Draw(rt, "w")
					rowNums[v] = w
					if w < 0 {
						rowAbs -= w
					} else {
						rowAbs += w
					}
				}
				den := rowAbs + 4
				for v := range n {
					if rowNums[v] != 0 || rapid.Bool().Draw(rt, "hasDeriv") {
						d0 := rapid.Int64Range(-2, 2).Draw(rt, "d0")
						d1 := rapid.Int64Range(-2, 2).Draw(rt, "d1")
						d2 := rapid.Int64Range(-2, 2).Draw(rt, "d2")
						d3 := rapid.Int64Range(-2, 2).Draw(rt, "d3")
						goEdges = append(goEdges, reducer.SemiringEdge[semiring.VectorDual4Value[float64]]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: semiring.VectorDual4Value[float64]{
								Primary: float64(rowNums[v]) / float64(den),
								Derivatives: [4]float64{
									float64(d0) / 4.0, float64(d1) / 4.0, float64(d2) / 4.0, float64(d3) / 4.0,
								},
							},
						})
						leanEdges = append(leanEdges, leanOracleEdge{
							Source: u, Target: v,
							Nums: []int64{rowNums[v], d0, d1, d2, d3},
							Dens: []int64{den, 4, 4, 4, 4},
						})
					}
				}
			}

			rig := semiring.VectorDual4[float64]{Base: semiring.LinearField{}}
			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, rig,
				reducer.SemiringGraph[semiring.VectorDual4Value[float64]]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.VectorDual4LinearFieldGuard(),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "vector_dual4", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]struct {
					Primary leanRational   `json:"primary"`
					Derivs  []leanRational `json:"derivs"`
				} `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					assertRationalClose(rt, resp.Values[i][j].Primary.toFloat64(rt), res.Values[i][j].Primary, "primary mismatch at (%d,%d)", i, j)
					require.Len(rt, resp.Values[i][j].Derivs, 4)
					for lane := range 4 {
						assertRationalClose(rt, resp.Values[i][j].Derivs[lane].toFloat64(rt), res.Values[i][j].Derivatives[lane],
							"deriv[%d] mismatch at (%d,%d)", lane, i, j)
					}
				}
			}
		})
	})

	t.Run("ProductTropicalBottleneck_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[semiring.Tuple[float64, float64]]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						cost := rapid.Int64Range(0, 20).Draw(rt, "cost")
						capVal := rapid.Int64Range(0, 40).Draw(rt, "cap")
						goEdges = append(goEdges, reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: semiring.Tuple[float64, float64]{
								First:  float64(cost) / 4.0,
								Second: float64(capVal) / 4.0,
							},
						})
						leanEdges = append(leanEdges, leanOracleEdge{
							Source: u, Target: v,
							Num: cost, Den: 4,
							Num2: capVal, Den2: 4,
						})
					}
				}
			}

			rig := semiring.Product[float64, float64]{
				SemiringA: semiring.TropicalMinPlus{},
				SemiringB: semiring.Bottleneck{},
			}
			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, rig,
				reducer.SemiringGraph[semiring.Tuple[float64, float64]]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.SemiringGuard[semiring.Tuple[float64, float64]]{},
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "product", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]struct {
					First  json.RawMessage `json:"first"`
					Second json.RawMessage `json:"second"`
				} `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					var s1 string
					if err := json.Unmarshal(resp.Values[i][j].First, &s1); err == nil && s1 == "inf" {
						require.True(rt, math.IsInf(res.Values[i][j].First, 1), "expected +Inf first at (%d,%d)", i, j)
					} else {
						var q leanRational
						require.NoError(rt, decodeJSONWithNumbers(resp.Values[i][j].First, &q))
						assertRationalClose(rt, q.toFloat64(rt), res.Values[i][j].First, "first mismatch at (%d,%d)", i, j)
					}
					var s2 string
					if err := json.Unmarshal(resp.Values[i][j].Second, &s2); err == nil && s2 == "inf" {
						require.True(rt, math.IsInf(res.Values[i][j].Second, 1), "expected +Inf second at (%d,%d)", i, j)
					} else {
						var q leanRational
						require.NoError(rt, decodeJSONWithNumbers(resp.Values[i][j].Second, &q))
						assertRationalClose(rt, q.toFloat64(rt), res.Values[i][j].Second, "second mismatch at (%d,%d)", i, j)
					}
				}
			}
		})
	})

	t.Run("LexicographicMinPlus_MUST_match_exact_Lean_oracle", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			m := rapid.IntRange(2, 4).Draw(rt, "m")
			k := rapid.IntRange(1, 4).Draw(rt, "k")
			n := m + k

			var goEdges []reducer.SemiringEdge[semiring.Tuple[float64, float64]]
			var leanEdges []leanOracleEdge
			for u := range n {
				for v := range n {
					if rapid.Bool().Draw(rt, "hasEdge") {
						p := rapid.Int64Range(0, 10).Draw(rt, "p")
						sc := rapid.Int64Range(0, 10).Draw(rt, "sc")
						goEdges = append(goEdges, reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
							SourceNode: graph.NodeID(u + 1), TargetNode: graph.NodeID(v + 1),
							Weight: semiring.Tuple[float64, float64]{
								First:  float64(p) / 4.0,
								Second: float64(sc) / 4.0,
							},
						})
						leanEdges = append(leanEdges, leanOracleEdge{
							Source: u, Target: v,
							Num: p, Den: 4,
							Num2: sc, Den2: 4,
						})
					}
				}
			}

			rig := semiring.Lexicographic[float64, float64]{
				SemiringA: semiring.TropicalMinPlus{},
				SemiringB: semiring.TropicalMinPlus{},
			}
			res, err := reducer.ReduceSemiringToCapturingStates(
				ctx, rig,
				reducer.SemiringGraph[semiring.Tuple[float64, float64]]{CapturingStates: makeCaps(m), Edges: goEdges},
				reducer.LexicographicGuard(reducer.TropicalMinPlusGuard(), reducer.TropicalMinPlusGuard().CheckEdge),
			)
			require.NoError(rt, err)

			raw := callLeanOracle(ctx, rt, bin, leanOracleRequest{
				Semiring: "lexicographic", NodeCount: n, CapturingCount: m, Edges: leanEdges,
			})
			var resp struct {
				Values [][]json.RawMessage `json:"values"`
			}
			require.NoError(rt, decodeJSONWithNumbers(raw, &resp))
			requireMatrixShape(rt, resp.Values, res.Values, m)
			for i := range m {
				for j := range m {
					var s string
					if err := json.Unmarshal(resp.Values[i][j], &s); err == nil && s == "inf" {
						require.True(rt, math.IsInf(res.Values[i][j].First, 1), "expected +Inf first at (%d,%d)", i, j)
						require.True(rt, math.IsInf(res.Values[i][j].Second, 1), "expected +Inf second at (%d,%d)", i, j)
					} else {
						var pair struct {
							First  leanRational `json:"first"`
							Second leanRational `json:"second"`
						}
						require.NoError(rt, decodeJSONWithNumbers(resp.Values[i][j], &pair))
						assertRationalClose(rt, pair.First.toFloat64(rt), res.Values[i][j].First, "first mismatch at (%d,%d)", i, j)
						assertRationalClose(rt, pair.Second.toFloat64(rt), res.Values[i][j].Second, "second mismatch at (%d,%d)", i, j)
					}
				}
			}
		})
	})
}

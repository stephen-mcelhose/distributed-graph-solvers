// Package viterbi provides a thin domain adapter for HMM trellis MAP path
// likelihood reduction ([semiring.MaxProduct]) and log-space forward
// marginalization ([semiring.Log]) over [reducer].
//
// Following the Solver -> Decoder split, [ReduceMAPLikelihoods] and
// [ReduceLogMarginals] collapse interior hidden states onto observable
// checkpoint states ([graph.CapturingStates]), and [LikelihoodTable.StepMAP]
// steps a boundary state belief vector across the pre-reduced table.
package viterbi

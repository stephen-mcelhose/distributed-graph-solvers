// Package factor provides a thin domain adapter for graphical-model variable
// elimination and marginalization over [semiring.SumProduct] and [reducer].
//
// Callers encode pairwise factor potentials as directed [Potential] edges
// between state assignments and designate separator/query states as
// [graph.CapturingStates]. Eliminating interior hidden state assignments sums
// out all internal paths via (∑, ×), returning an unnormalized [MarginalTable].
package factor

// Package kron provides a thin domain adapter for electrical network and
// weighted graph Laplacian Kron reduction over [reducer.StateReducer].
//
// Callers describe a [Grid] of passive transmission [Line] admittances and
// designate generator/tie buses as [graph.CapturingStates]. Eliminating all
// interior load buses (zero current injection) yields an exact physically
// equivalent [ReducedCircuit] preserving nodal current-voltage relations and
// effective resistances.
package kron

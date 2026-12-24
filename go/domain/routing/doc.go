// Package routing provides thin domain adapters for network shortest-path,
// widest-path (bottleneck capacity), and multi-objective cost/hop routing over
// [reducer] and [semiring].
//
// Callers describe a [Topology] of directed [Link] weights and designate border
// routers as [graph.CapturingStates]. Eliminating all interior transit routers
// produces a compact boundary [RouteTable] or [CostHopRouteTable] aligned to
// BoundaryRouters order.
package routing

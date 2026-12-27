// Package agent provides a thin domain frontend for analyzing cyclic AI agent
// workflows (planner -> tool -> verifier retry loops) at declared subsystem
// boundary states (e.g., PromptIngress, Resolved, EscalatedToHuman).
//
// It wraps [semiring.SecondOrderExpectation] and [semiring.VectorDual4] behind
// operational agent metrics (completion probability, mean latency, tail-risk
// standard deviation, hops, token cost, and surprisal) in a single reduction pass.
package agent

/-
Executable exact algebraic oracle (`lake exe dgs-oracle`) for differential testing
against Go (`go/reducer/lean_oracle_test.go`) and Python.

Reads a JSON graph request from stdin using exact integer fractions (`num / den`),
optional composite fields (`num2 / den2`, `nums / dens`), or `tokens : Array Nat` so
Lean computes over exact `ℚ` / `ℕ` / `List ℕ` / `Bool` with ZERO floating-point drift,
using the exact same `computeStar2x2` / `eliminateTwoNodes` / `eliminateOneNode`
algebra verified in `BlockStar2x2.lean` and `BlockElimination.lean`.

Algebraic tricks reused from `docs/math-toolbox.md` (all formally proved in
`formal/DGS/` with 0 `sorry`):
  - `T-02` (`FundamentalForm.lean`): Equilibrium linear Schur `S = A - B D⁻¹ C` via `M ↦ I - M` shift (`solveLinearSchur`)
  - `T-04` (`BlockStar2x2.lean`, `BlockElimination.lean`): Non-idempotent 2×2 block closure `computeStar2x2` (`stepEliminatePair`)
  - `T-13` (`SemiringCatalog.lean`): Dual-number tangent lift `dualStarSemiring` (`solveDual`, `solveVectorDual4` via 4-lane `productSemiring` homomorphism) and nested dual numbers `Dual(Dual(ℚ))` for exact 2nd-order moments (`solveSecondOrderExpectation`)

Each elimination step materializes the reduced submatrix into an `Array (Array α)`
(`O(k · n²)` time, avoiding exponential closure nesting) and enforces explicit convergence
guards returning `Except String` (non-zero exit code on singular pivots or divergent cycles).
-/
import Lean.Data.Json
import DGS.StarSemiring
import DGS.SemiringCatalog
import DGS.BlockStar2x2
import DGS.BlockElimination

open Lean

namespace DGS.Oracle

/--
Directed edge with backward-compatible exact payloads:
  - Scalar rational / natural: `num / den` (`den > 0`)
  - Optional pair rigs (`expectation`, `dual`, `product`, `lexicographic`): `num2 / den2`
  - Optional tuple rigs (`second_order_expectation`, `vector_dual4`): `nums`, `dens`
  - Optional token sequence rig (`shortlex`): `tokens`
-/
structure EdgeRequest where
  source : Nat
  target : Nat
  num : Int := 0
  den : Int := 1
  num2 : Int := 0
  den2 : Int := 1
  nums : Array Int := #[]
  dens : Array Int := #[]
  tokens : Array Nat := #[]
  deriving Repr

/-- JSON request payload for `dgs-oracle`. -/
structure OracleRequest where
  semiring : String
  nodeCount : Nat
  capturingCount : Nat
  edges : Array EdgeRequest
  deriving Repr

def getOptObjValAs {α : Type} [FromJson α] (j : Json) (key : String) (default : α) :
    Except String α :=
  match j.getObjVal? key with
  | .error _ => .ok default
  | .ok val => fromJson? val

def parseEdge (nodeCount : Nat) (j : Json) : Except String EdgeRequest := do
  let source ← j.getObjValAs? Nat "source"
  let target ← j.getObjValAs? Nat "target"
  let num ← getOptObjValAs j "num" (0 : Int)
  let den ← getOptObjValAs j "den" (1 : Int)
  let num2 ← getOptObjValAs j "num2" (0 : Int)
  let den2 ← getOptObjValAs j "den2" (1 : Int)
  let nums ← getOptObjValAs j "nums" (#[] : Array Int)
  let dens ← getOptObjValAs j "dens" (#[] : Array Int)
  let tokens ← getOptObjValAs j "tokens" (#[] : Array Nat)
  if den ≤ 0 then throw "edge denominator must be > 0"
  if den2 ≤ 0 then throw "edge secondary denominator must be > 0"
  if nums.size != dens.size then
    throw s!"edge nums length ({nums.size}) != dens length ({dens.size})"
  for d in dens do
    if d ≤ 0 then throw "edge tuple denominator must be > 0"
  if source ≥ nodeCount || target ≥ nodeCount then
    throw s!"edge ({source}, {target}) out of bounds for node_count={nodeCount}"
  return { source, target, num, den, num2, den2, nums, dens, tokens }

def parseRequest (j : Json) : Except String OracleRequest := do
  let semiring ← j.getObjValAs? String "semiring"
  let nodeCount ← j.getObjValAs? Nat "node_count"
  let capturingCount ← j.getObjValAs? Nat "capturing_count"
  if capturingCount > nodeCount then
    throw s!"capturing_count ({capturingCount}) exceeds node_count ({nodeCount})"
  let edgesJson ← j.getObjValAs? (Array Json) "edges"
  let edges ← edgesJson.mapM (parseEdge nodeCount)
  return { semiring, nodeCount, capturingCount, edges }

/-- Build an `n × n` dense adjacency grid accumulating duplicate edges with `s.plus`. -/
def buildDenseMatrix {α : Type} (s : DGS.StarSemiring α) (nodeCount : Nat)
    (edges : Array EdgeRequest) (toVal : EdgeRequest → Except String α) :
    Except String (Array (Array α)) :=
  letI : Inhabited α := ⟨s.zero⟩
  do
    let mut grid : Array (Array α) := Array.replicate nodeCount (Array.replicate nodeCount s.zero)
    for e in edges do
      let w ← toVal e
      let cur := (grid[e.source]!)[e.target]!
      let next := s.plus cur w
      grid := grid.modify e.source (fun row => row.set! e.target next)
    return grid

/-- Lookup helper reading `(i, j)` from a materialized `Array (Array α)`. -/
def readCell {α : Type} (zero : α) (grid : Array (Array α)) (i j : Nat) : α :=
  match grid[i]? with
  | some row => row.getD j zero
  | none => zero

/--
Materialize a single 2×2 block elimination step on pivots `(p0, p1)` into a fresh
`(rem - 2) × (rem - 2)` grid using `DGS.eliminateTwoNodes`, after running the
semiring-specific pivot-pair convergence guard `checkPair`.
-/
def stepEliminatePair {α : Type} (s : DGS.StarSemiring α)
    (checkPair : DGS.Matrix2x2 α → Except String Unit)
    (rem : Nat) (grid : Array (Array α)) : Except String (Array (Array α)) := do
  let p1 := rem - 1
  let p0 := rem - 2
  let mat := readCell s.zero grid
  let pivot : DGS.Matrix2x2 α := ⟨mat p0 p0, mat p0 p1, mat p1 p0, mat p1 p1⟩
  checkPair pivot
  let nextMat := DGS.eliminateTwoNodes s mat p0 p1
  let nextSize := rem - 2
  let mut out : Array (Array α) := Array.mkEmpty nextSize
  for i in [:nextSize] do
    let mut row : Array α := Array.mkEmpty nextSize
    for j in [:nextSize] do
      row := row.push (nextMat i j)
    out := out.push row
  return out

/--
Materialize a single 1×1 scalar elimination step on pivot `p0` into a fresh
`(rem - 1) × (rem - 1)` grid using `DGS.eliminateOneNode`, after running the
semiring-specific scalar convergence guard `checkScalar`.
-/
def stepEliminateScalar {α : Type} (s : DGS.StarSemiring α)
    (checkScalar : α → Except String Unit)
    (rem : Nat) (grid : Array (Array α)) : Except String (Array (Array α)) := do
  let p0 := rem - 1
  let mat := readCell s.zero grid
  checkScalar (mat p0 p0)
  let nextMat := DGS.eliminateOneNode s mat p0
  let nextSize := rem - 1
  let mut out : Array (Array α) := Array.mkEmpty nextSize
  for i in [:nextSize] do
    let mut row : Array α := Array.mkEmpty nextSize
    for j in [:nextSize] do
      row := row.push (nextMat i j)
    out := out.push row
  return out

/--
Eliminate internal nodes `capturingCount .. nodeCount - 1` from the tail in 2×2 pairs
plus any odd 1×1 tail, materializing each step so runtime is `O(k · n²)` instead of
exponential in `k`.
-/
def eliminateInternalNodesFromTail {α : Type} (s : DGS.StarSemiring α)
    (checkScalar : α → Except String Unit)
    (checkPair : DGS.Matrix2x2 α → Except String Unit)
    (capturingCount : Nat) : Nat → Array (Array α) → Except String (Array (Array α))
  | rem, grid =>
    if rem ≤ capturingCount then
      .ok grid
    else if h : rem - capturingCount ≥ 2 then
      do
        let next ← stepEliminatePair s checkPair rem grid
        eliminateInternalNodesFromTail s checkScalar checkPair capturingCount (rem - 2) next
    else
      do
        let next ← stepEliminateScalar s checkScalar rem grid
        eliminateInternalNodesFromTail s checkScalar checkPair capturingCount (rem - 1) next
termination_by rem => rem

def ratToJson (q : ℚ) : Json :=
  Json.mkObj [("num", Json.num q.num), ("den", Json.num (Int.ofNat q.den))]

def matrixToJson {α : Type} (capturingCount : Nat) (grid : Array (Array α))
    (zero : α) (cellToJson : α → Json) : Json :=
  let rows := (List.range capturingCount).map fun i =>
    Json.arr (((List.range capturingCount).map fun j =>
      cellToJson (readCell zero grid i j)).toArray)
  Json.mkObj [("values", Json.arr rows.toArray)]

-- ---- Convergence guards matching `go/reducer/guards.go` ----

def checkTropicalScalar (a : DGS.TropicalMinPlusValue) : Except String Unit :=
  match a with
  | .posInf => .ok ()
  | .finite q =>
    if q < 0 then .error s!"tropical negative self-loop detected: {q}" else .ok ()

def checkTropicalPair (d : DGS.Matrix2x2 DGS.TropicalMinPlusValue) : Except String Unit := do
  checkTropicalScalar d.m00
  checkTropicalScalar d.m11
  let s := DGS.tropicalMinPlus
  let loop00 := s.plus d.m00 (s.times d.m01 (s.times (s.star d.m11) d.m10))
  match loop00 with
  | .posInf => .ok ()
  | .finite q =>
    if q < 0 then .error s!"tropical negative 2-cycle detected: {q}" else .ok ()

def checkTropicalMaxScalar (a : DGS.TropicalMaxPlusValue) : Except String Unit :=
  match a with
  | .negInf => .ok ()
  | .finite q =>
    if q > 0 then .error s!"tropical max-plus positive self-loop detected: {q}" else .ok ()

def checkTropicalMaxPair (d : DGS.Matrix2x2 DGS.TropicalMaxPlusValue) : Except String Unit := do
  checkTropicalMaxScalar d.m00
  checkTropicalMaxScalar d.m11
  let s := DGS.tropicalMaxPlus
  let loop00 := s.plus d.m00 (s.times d.m01 (s.times (s.star d.m11) d.m10))
  match loop00 with
  | .negInf => .ok ()
  | .finite q =>
    if q > 0 then .error s!"tropical max-plus positive 2-cycle detected: {q}" else .ok ()

def checkRationalScalar (a : ℚ) : Except String Unit :=
  if 1 - a == 0 then .error "singular rational pivot: 1 - a == 0" else .ok ()

def checkRationalPair (d : DGS.Matrix2x2 ℚ) : Except String Unit := do
  checkRationalScalar d.m11
  let s := DGS.exactRationalField
  let loop00 := s.plus d.m00 (s.times d.m01 (s.times (s.star d.m11) d.m10))
  checkRationalScalar loop00

def checkSubStochasticScalar (a : ℚ) : Except String Unit :=
  if a < 0 || a ≥ 1 then .error s!"divergent substochastic pivot: {a}" else .ok ()

def checkSubStochasticPair (d : DGS.Matrix2x2 ℚ) : Except String Unit := do
  checkSubStochasticScalar d.m00
  checkSubStochasticScalar d.m11
  let s := DGS.exactRationalField
  let loop00 := s.plus d.m00 (s.times d.m01 (s.times (s.star d.m11) d.m10))
  checkSubStochasticScalar loop00

def checkSumProductScalar (a : DGS.NonNegRat) : Except String Unit :=
  checkSubStochasticScalar a.val

def checkSumProductPair (d : DGS.Matrix2x2 DGS.NonNegRat) : Except String Unit :=
  checkSubStochasticPair ⟨d.m00.val, d.m01.val, d.m10.val, d.m11.val⟩

def checkExpectationScalar (a : DGS.ExpectationRat) : Except String Unit :=
  checkSubStochasticScalar a.probability

def checkExpectationPair (d : DGS.Matrix2x2 DGS.ExpectationRat) : Except String Unit :=
  checkSubStochasticPair ⟨d.m00.probability, d.m01.probability, d.m10.probability, d.m11.probability⟩

def checkDualScalar (a : DGS.Dual ℚ) : Except String Unit :=
  checkRationalScalar a.primary

def checkDualPair (d : DGS.Matrix2x2 (DGS.Dual ℚ)) : Except String Unit :=
  checkRationalPair ⟨d.m00.primary, d.m01.primary, d.m10.primary, d.m11.primary⟩

def checkSecondOrderScalar (a : DGS.Dual (DGS.Dual ℚ)) : Except String Unit :=
  checkSubStochasticScalar a.primary.primary

def checkSecondOrderPair (d : DGS.Matrix2x2 (DGS.Dual (DGS.Dual ℚ))) : Except String Unit :=
  checkSubStochasticPair
    ⟨d.m00.primary.primary, d.m01.primary.primary, d.m10.primary.primary, d.m11.primary.primary⟩

def checkLexMinPlusScalar (a : DGS.LexMinPlusValue) : Except String Unit :=
  match a with
  | .posInf => .ok ()
  | .finite p s =>
    if p < 0 || (p == 0 && s < 0) then
      .error s!"lexicographic min-plus negative self-loop detected: ({p}, {s})"
    else
      .ok ()

def checkLexMinPlusPair (d : DGS.Matrix2x2 DGS.LexMinPlusValue) : Except String Unit := do
  checkLexMinPlusScalar d.m00
  checkLexMinPlusScalar d.m11
  let s := DGS.lexicographicMinPlus
  let loop00 := s.plus d.m00 (s.times d.m01 (s.times (s.star d.m11) d.m10))
  checkLexMinPlusScalar loop00

-- ---- Per-semiring exact solvers ----

def solveTropical (req : OracleRequest) : Except String Json := do
  let s := DGS.tropicalMinPlus
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    .ok (DGS.TropicalMinPlusValue.finite ((e.num : ℚ) / (e.den : ℚ))))
  let reduced ← eliminateInternalNodesFromTail s checkTropicalScalar checkTropicalPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    match cell with
    | .posInf => Json.str "inf"
    | .finite q => ratToJson q

def solveTropicalMax (req : OracleRequest) : Except String Json := do
  let s := DGS.tropicalMaxPlus
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    .ok (DGS.TropicalMaxPlusValue.finite ((e.num : ℚ) / (e.den : ℚ))))
  let reduced ← eliminateInternalNodesFromTail s checkTropicalMaxScalar checkTropicalMaxPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    match cell with
    | .negInf => Json.str "-inf"
    | .finite q => ratToJson q

def solveBottleneck (req : OracleRequest) : Except String Json := do
  let s := DGS.bottleneckCapacity
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    let q : ℚ := (e.num : ℚ) / (e.den : ℚ)
    if h : 0 ≤ q then .ok (DGS.BottleneckCapacity.finite q h)
    else .error s!"bottleneck edge capacity must be >= 0, got {q}")
  let reduced ← eliminateInternalNodesFromTail s (fun _ => .ok ()) (fun _ => .ok ())
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    match cell with
    | .infinite => Json.str "inf"
    | .finite q _ => ratToJson q

def solveMaxProduct (req : OracleRequest) : Except String Json := do
  let s := DGS.maxProduct
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    let q : ℚ := (e.num : ℚ) / (e.den : ℚ)
    if h : 0 ≤ q ∧ q ≤ 1 then .ok ⟨q, h⟩
    else .error s!"max_product edge probability must be in [0, 1], got {q}")
  let reduced ← eliminateInternalNodesFromTail s (fun _ => .ok ()) (fun _ => .ok ())
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell => ratToJson cell.val

def solveSumProduct (req : OracleRequest) : Except String Json := do
  let s := DGS.sumProduct
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    let q : ℚ := (e.num : ℚ) / (e.den : ℚ)
    if h : 0 ≤ q then .ok ⟨q, h⟩
    else .error s!"sum_product edge weight must be >= 0, got {q}")
  let reduced ← eliminateInternalNodesFromTail s checkSumProductScalar checkSumProductPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell => ratToJson cell.val

def solveBoolean (req : OracleRequest) : Except String Json := do
  let s := DGS.booleanReachability
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e => .ok (e.num != 0))
  let reduced ← eliminateInternalNodesFromTail s (fun _ => .ok ()) (fun _ => .ok ())
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero Json.bool

def solveDivisibility (req : OracleRequest) : Except String Json := do
  let s := DGS.divisibilityConway.toStarSemiring
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    if e.num < 0 then .error s!"divisibility edge must be >= 0, got {e.num}"
    else .ok e.num.toNat)
  let reduced ← eliminateInternalNodesFromTail s (fun _ => .ok ()) (fun _ => .ok ())
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero (fun n => Json.num (Int.ofNat n))

def solveDualDivisibility (req : OracleRequest) : Except String Json := do
  let s := DGS.dualDivisibilityConway.toStarSemiring
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    if e.num < 0 then .error s!"dual_divisibility edge must be >= 0, got {e.num}"
    else .ok e.num.toNat)
  let reduced ← eliminateInternalNodesFromTail s (fun _ => .ok ()) (fun _ => .ok ())
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero (fun n => Json.num (Int.ofNat n))

def solveShortLex (req : OracleRequest) : Except String Json := do
  let s := DGS.shortLex
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    .ok (some e.tokens.toList))
  let reduced ← eliminateInternalNodesFromTail s (fun _ => .ok ()) (fun _ => .ok ())
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    match cell with
    | none => Json.str "unreachable"
    | some toks => Json.arr (toks.map (fun n => Json.num (Int.ofNat n))).toArray

def solveExpectation (req : OracleRequest) : Except String Json := do
  let s := DGS.expectationSemiring
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    let p : ℚ := (e.num : ℚ) / (e.den : ℚ)
    let v : ℚ := (e.num2 : ℚ) / (e.den2 : ℚ)
    if h : 0 ≤ p then
      .ok { probability := p, probability_nonneg := h, weightedValue := v }
    else .error s!"expectation edge probability must be >= 0, got {p}")
  let reduced ← eliminateInternalNodesFromTail s checkExpectationScalar checkExpectationPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    Json.mkObj [("p", ratToJson cell.probability), ("v", ratToJson cell.weightedValue)]

/--
Exact rational second-order expectation via `T-13` nested dual numbers
`Dual(Dual(ℚ))` (`dualStarSemiring (dualStarSemiring exactRationalField)`).
Edge payload uses 4-element `nums`/`dens`: `[p, r, s, t]`.
-/
def solveSecondOrderExpectation (req : OracleRequest) : Except String Json := do
  let s := DGS.dualStarSemiring (DGS.dualStarSemiring DGS.exactRationalField)
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e => do
    if e.nums.size != 4 then
      throw s!"second_order_expectation edge requires 4-tuple nums/dens, got {e.nums.size}"
    let p : ℚ := (e.nums[0]! : ℚ) / (e.dens[0]! : ℚ)
    let r : ℚ := (e.nums[1]! : ℚ) / (e.dens[1]! : ℚ)
    let sv : ℚ := (e.nums[2]! : ℚ) / (e.dens[2]! : ℚ)
    let t : ℚ := (e.nums[3]! : ℚ) / (e.dens[3]! : ℚ)
    if p < 0 then throw s!"second_order_expectation edge probability must be >= 0, got {p}"
    return {
      primary := { primary := p, derivative := r },
      derivative := { primary := sv, derivative := t }
    })
  let reduced ← eliminateInternalNodesFromTail s checkSecondOrderScalar checkSecondOrderPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    Json.mkObj [
      ("p", ratToJson cell.primary.primary),
      ("r", ratToJson cell.primary.derivative),
      ("s", ratToJson cell.derivative.primary),
      ("t", ratToJson cell.derivative.derivative)
    ]

/-- Exact rational `Dual[LinearField]` via `T-13` (`dualStarSemiring exactRationalField`). -/
def solveDual (req : OracleRequest) : Except String Json := do
  let s := DGS.dualStarSemiring DGS.exactRationalField
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    .ok { primary := (e.num : ℚ) / (e.den : ℚ), derivative := (e.num2 : ℚ) / (e.den2 : ℚ) })
  let reduced ← eliminateInternalNodesFromTail s checkDualScalar checkDualPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    Json.mkObj [("primary", ratToJson cell.primary), ("deriv", ratToJson cell.derivative)]

/--
Exact rational `VectorDual4[LinearField]` via `T-13` + `productSemiring`:
4 parallel `Dual(ℚ)` channels sharing the same primary `p` and carrying 4 independent
partial derivatives `[d0, d1, d2, d3]`. Edge payload uses 5-element `nums`/`dens`:
`[p, d0, d1, d2, d3]`.
-/
def solveVectorDual4 (req : OracleRequest) : Except String Json := do
  let d := DGS.dualStarSemiring DGS.exactRationalField
  let s := DGS.productSemiring d (DGS.productSemiring d (DGS.productSemiring d d))
  let checkScalar := fun (x : DGS.Dual ℚ × (DGS.Dual ℚ × (DGS.Dual ℚ × DGS.Dual ℚ))) =>
    checkDualScalar x.1
  let checkPair := fun (m : DGS.Matrix2x2 (DGS.Dual ℚ × (DGS.Dual ℚ × (DGS.Dual ℚ × DGS.Dual ℚ)))) =>
    checkDualPair ⟨m.m00.1, m.m01.1, m.m10.1, m.m11.1⟩
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e => do
    if e.nums.size != 5 then
      throw s!"vector_dual4 edge requires 5-tuple nums/dens [p, d0, d1, d2, d3], got {e.nums.size}"
    let p : ℚ := (e.nums[0]! : ℚ) / (e.dens[0]! : ℚ)
    let d0 : ℚ := (e.nums[1]! : ℚ) / (e.dens[1]! : ℚ)
    let d1 : ℚ := (e.nums[2]! : ℚ) / (e.dens[2]! : ℚ)
    let d2 : ℚ := (e.nums[3]! : ℚ) / (e.dens[3]! : ℚ)
    let d3 : ℚ := (e.nums[4]! : ℚ) / (e.dens[4]! : ℚ)
    return ({ primary := p, derivative := d0 },
      ({ primary := p, derivative := d1 },
        ({ primary := p, derivative := d2 }, { primary := p, derivative := d3 }))))
  let reduced ← eliminateInternalNodesFromTail s checkScalar checkPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    Json.mkObj [
      ("primary", ratToJson cell.1.primary),
      ("derivs", Json.arr #[
        ratToJson cell.1.derivative,
        ratToJson cell.2.1.derivative,
        ratToJson cell.2.2.1.derivative,
        ratToJson cell.2.2.2.derivative
      ])
    ]

/-- Exact `Product[TropicalMinPlus, Bottleneck]` via `productSemiring`. -/
def solveProduct (req : OracleRequest) : Except String Json := do
  let s := DGS.productSemiring DGS.tropicalMinPlus DGS.bottleneckCapacity
  let checkScalar := fun (x : DGS.TropicalMinPlusValue × DGS.BottleneckCapacity) =>
    checkTropicalScalar x.1
  let checkPair := fun (m : DGS.Matrix2x2 (DGS.TropicalMinPlusValue × DGS.BottleneckCapacity)) =>
    checkTropicalPair ⟨m.m00.1, m.m01.1, m.m10.1, m.m11.1⟩
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e => do
    let cost : ℚ := (e.num : ℚ) / (e.den : ℚ)
    let cap : ℚ := (e.num2 : ℚ) / (e.den2 : ℚ)
    if h : 0 ≤ cap then
      return (DGS.TropicalMinPlusValue.finite cost, DGS.BottleneckCapacity.finite cap h)
    else
      throw s!"product bottleneck capacity must be >= 0, got {cap}")
  let reduced ← eliminateInternalNodesFromTail s checkScalar checkPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    let firstJson := match cell.1 with
      | .posInf => Json.str "inf"
      | .finite q => ratToJson q
    let secondJson := match cell.2 with
      | .infinite => Json.str "inf"
      | .finite q _ => ratToJson q
    Json.mkObj [("first", firstJson), ("second", secondJson)]

/-- Exact `Lexicographic[TropicalMinPlus, TropicalMinPlus]` via `lexicographicMinPlus`. -/
def solveLexicographic (req : OracleRequest) : Except String Json := do
  let s := DGS.lexicographicMinPlus
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    let p : ℚ := (e.num : ℚ) / (e.den : ℚ)
    let sc : ℚ := (e.num2 : ℚ) / (e.den2 : ℚ)
    .ok (DGS.LexMinPlusValue.finite p sc))
  let reduced ← eliminateInternalNodesFromTail s checkLexMinPlusScalar checkLexMinPlusPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    match cell with
    | .posInf => Json.str "inf"
    | .finite p sc => Json.mkObj [("first", ratToJson p), ("second", ratToJson sc)]

def solveMarkov (req : OracleRequest) : Except String Json := do
  let s := DGS.exactRationalField
  let grid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    .ok ((e.num : ℚ) / (e.den : ℚ)))
  let reduced ← eliminateInternalNodesFromTail s checkRationalScalar checkRationalPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero ratToJson

/--
Exact rational equilibrium linear Schur `S = A - B D⁻¹ C` via `T-02` shifting `M_eq ↦ I - M_eq`:
since `(I - (I - M_eq)) = M_eq`, `star` on `I - M_eq` computes `(I - (I - D))⁻¹ = D⁻¹`,
and `I - (I - A + (-B) D⁻¹ (-C)) = A - B D⁻¹ C`.
-/
def solveLinearSchur (req : OracleRequest) : Except String Json := do
  let s := DGS.exactRationalField
  let rawGrid ← buildDenseMatrix s req.nodeCount req.edges (fun e =>
    .ok ((e.num : ℚ) / (e.den : ℚ)))
  -- Shift M -> I - M so that star(I - D) = (I - (I - D))⁻¹ = D⁻¹.
  let mut shifted : Array (Array ℚ) := Array.mkEmpty req.nodeCount
  for i in [:req.nodeCount] do
    let mut row : Array ℚ := Array.mkEmpty req.nodeCount
    for j in [:req.nodeCount] do
      let diag : ℚ := if i == j then 1 else 0
      row := row.push (diag - readCell 0 rawGrid i j)
    shifted := shifted.push row
  let reducedShifted ← eliminateInternalNodesFromTail s checkRationalScalar checkRationalPair
    req.capturingCount req.nodeCount shifted
  -- Recover S = I - reducedShifted = A - B D⁻¹ C.
  let rows := (List.range req.capturingCount).map fun i =>
    Json.arr (((List.range req.capturingCount).map fun j =>
      let diag : ℚ := if i == j then 1 else 0
      ratToJson (diag - readCell 0 reducedShifted i j)).toArray)
  return Json.mkObj [("values", Json.arr rows.toArray)]

def dispatchRequest (req : OracleRequest) : Except String Json :=
  match req.semiring with
  | "tropical_min_plus" => solveTropical req
  | "tropical_max_plus" => solveTropicalMax req
  | "bottleneck" => solveBottleneck req
  | "max_product" => solveMaxProduct req
  | "sum_product" => solveSumProduct req
  | "boolean" => solveBoolean req
  | "divisibility" => solveDivisibility req
  | "dual_divisibility" => solveDualDivisibility req
  | "shortlex" => solveShortLex req
  | "expectation" => solveExpectation req
  | "second_order_expectation" => solveSecondOrderExpectation req
  | "dual" => solveDual req
  | "vector_dual4" => solveVectorDual4 req
  | "product" => solveProduct req
  | "lexicographic" => solveLexicographic req
  | "markov_absorbing" => solveMarkov req
  | "equilibrium_linear_schur" => solveLinearSchur req
  | other => .error s!"unsupported semiring: {other}"

end DGS.Oracle

def main : IO Unit := do
  let stdin ← IO.getStdin
  let input ← stdin.readToEnd
  match Lean.Json.parse input with
  | .error err =>
    IO.eprintln s!"json parse error: {err}"
    IO.Process.exit 1
  | .ok j =>
    match DGS.Oracle.parseRequest j with
    | .error err =>
      IO.eprintln s!"request parse error: {err}"
      IO.Process.exit 1
    | .ok req =>
      match DGS.Oracle.dispatchRequest req with
      | .error err =>
        IO.eprintln s!"oracle error: {err}"
        IO.Process.exit 1
      | .ok out =>
        IO.println out.compress

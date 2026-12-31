/-
Executable exact algebraic oracle (`lake exe dgs-oracle`) for differential testing
against Go (`go/reducer/lean_oracle_test.go`) and Python.

Reads a JSON graph request from stdin using exact integer fractions (`num / den`) so
Lean computes over exact `ℚ` / `TropicalMinPlusValue` / `Bool` with ZERO floating-point
drift, using the exact same `computeStar2x2` / `eliminateTwoNodes` / `eliminateOneNode`
algebra verified in `BlockStar2x2.lean` and `BlockElimination.lean`.

Each elimination step materializes the reduced submatrix into an `Array (Array α)`
(`O(k · n²)` time, avoiding exponential closure nesting) and enforces explicit convergence
guards returning `Except String` (non-zero exit code on singular pivots or negative cycles).
-/
import Lean.Data.Json
import DGS.StarSemiring
import DGS.SemiringCatalog
import DGS.BlockStar2x2
import DGS.BlockElimination

open Lean

namespace DGS.Oracle

/-- Directed edge with exact rational weight `num / den` (`den > 0`). -/
structure EdgeRequest where
  source : Nat
  target : Nat
  num : Int
  den : Int
  deriving Repr

/-- JSON request payload for `dgs-oracle`. -/
structure OracleRequest where
  semiring : String
  nodeCount : Nat
  capturingCount : Nat
  edges : Array EdgeRequest
  deriving Repr

def parseEdge (nodeCount : Nat) (j : Json) : Except String EdgeRequest := do
  let source ← j.getObjValAs? Nat "source"
  let target ← j.getObjValAs? Nat "target"
  let num ← j.getObjValAs? Int "num"
  let den ← j.getObjValAs? Int "den"
  if den ≤ 0 then throw "edge denominator must be > 0"
  if source ≥ nodeCount || target ≥ nodeCount then
    throw s!"edge ({source}, {target}) out of bounds for node_count={nodeCount}"
  return { source, target, num, den }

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
    (edges : Array EdgeRequest) (toVal : Int → Int → α) : Array (Array α) :=
  letI : Inhabited α := ⟨s.zero⟩
  Id.run do
    let mut grid : Array (Array α) := Array.replicate nodeCount (Array.replicate nodeCount s.zero)
    for e in edges do
      let cur := (grid[e.source]!)[e.target]!
      let next := s.plus cur (toVal e.num e.den)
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

def checkRationalScalar (a : ℚ) : Except String Unit :=
  if 1 - a == 0 then .error "singular rational pivot: 1 - a == 0" else .ok ()

def checkRationalPair (d : DGS.Matrix2x2 ℚ) : Except String Unit := do
  checkRationalScalar d.m11
  let s := DGS.exactRationalField
  let loop00 := s.plus d.m00 (s.times d.m01 (s.times (s.star d.m11) d.m10))
  checkRationalScalar loop00

-- ---- Per-semiring exact solvers ----

def solveTropical (req : OracleRequest) : Except String Json := do
  let s := DGS.tropicalMinPlus
  let grid := buildDenseMatrix s req.nodeCount req.edges (fun num den =>
    DGS.TropicalMinPlusValue.finite ((num : ℚ) / (den : ℚ)))
  let reduced ← eliminateInternalNodesFromTail s checkTropicalScalar checkTropicalPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero fun cell =>
    match cell with
    | .posInf => Json.str "inf"
    | .finite q => ratToJson q

def solveBoolean (req : OracleRequest) : Except String Json := do
  let s := DGS.booleanReachability
  let grid := buildDenseMatrix s req.nodeCount req.edges (fun num _ => num != 0)
  let reduced ← eliminateInternalNodesFromTail s (fun _ => .ok ()) (fun _ => .ok ())
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero Json.bool

def solveMarkov (req : OracleRequest) : Except String Json := do
  let s := DGS.exactRationalField
  let grid := buildDenseMatrix s req.nodeCount req.edges (fun num den =>
    (num : ℚ) / (den : ℚ))
  let reduced ← eliminateInternalNodesFromTail s checkRationalScalar checkRationalPair
    req.capturingCount req.nodeCount grid
  return matrixToJson req.capturingCount reduced s.zero ratToJson

/--
Exact rational equilibrium linear Schur `S = A - B D⁻¹ C` via shifting `M_eq ↦ I - M_eq`:
since `(I - (I - M_eq)) = M_eq`, `star` on `I - M_eq` computes `(I - (I - D))⁻¹ = D⁻¹`,
and `I - (I - A + (-B) D⁻¹ (-C)) = A - B D⁻¹ C`.
-/
def solveLinearSchur (req : OracleRequest) : Except String Json := do
  let s := DGS.exactRationalField
  let rawGrid := buildDenseMatrix s req.nodeCount req.edges (fun num den =>
    (num : ℚ) / (den : ℚ))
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
  | "boolean" => solveBoolean req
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

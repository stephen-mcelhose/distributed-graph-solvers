/-
Executable exact algebraic oracle (`lake exe dgs-oracle`) for differential testing
against Go (`go/reducer/lean_oracle_test.go`) and Python.

Reads a JSON graph request from stdin using exact integer fractions (`num / den`) so
Lean computes over exact `ℚ` / `TropicalVal` / `Bool` with ZERO floating-point drift,
using our formally verified `eliminateTwoNodes` and `eliminateOneNode` kernels.
-/
import Lean.Data.Json
import DGS.StarSemiring
import DGS.SemiringCatalog
import DGS.BlockElimination

open Lean

namespace DGS.Oracle

structure EdgeReq where
  u : Nat
  v : Nat
  num : Int
  den : Int
  deriving Repr

structure OracleReq where
  semiring : String
  n : Nat
  m : Nat
  edges : Array EdgeReq
  deriving Repr

def parseEdge (j : Json) : Except String EdgeReq := do
  let u ← j.getObjValAs? Nat "u"
  let v ← j.getObjValAs? Nat "v"
  let num ← j.getObjValAs? Int "num"
  let den ← j.getObjValAs? Int "den"
  if den ≤ 0 then throw "edge denominator must be > 0"
  return { u, v, num, den }

def parseReq (j : Json) : Except String OracleReq := do
  let semiring ← j.getObjValAs? String "semiring"
  let n ← j.getObjValAs? Nat "n"
  let m ← j.getObjValAs? Nat "m"
  let edgesJson ← j.getObjValAs? (Array Json) "edges"
  let edges ← edgesJson.mapM parseEdge
  return { semiring, n, m, edges }

/-- Eliminate internal nodes `m .. n-1` from the tail in 2×2 pairs + odd 1×1 tail. -/
def reduceTail {α : Type} (s : DGS.StarSemiring α) (m : Nat) :
    Nat → (Nat → Nat → α) → (Nat → Nat → α)
  | rem, mat =>
    if rem ≤ m then
      mat
    else if rem - m ≥ 2 then
      let p1 := rem - 1
      let p0 := rem - 2
      reduceTail s m (rem - 2) (DGS.eliminateTwoNodes s mat p0 p1)
    else
      let p0 := rem - 1
      reduceTail s m (rem - 1) (DGS.eliminateOneNode s mat p0)

def buildDenseMatrix {α : Type} (s : DGS.StarSemiring α) (n : Nat)
    (edges : Array EdgeReq) (toVal : Int → Int → α) : Array (Array α) :=
  letI : Inhabited α := ⟨s.zero⟩
  Id.run do
    let mut grid : Array (Array α) := Array.replicate n (Array.replicate n s.zero)
    for e in edges do
      if e.u < n && e.v < n then
        let cur := (grid[e.u]!)[e.v]!
        let next := s.plus cur (toVal e.num e.den)
        grid := grid.set! e.u ((grid[e.u]!).set! e.v next)
    return grid

def gridToFn {α : Type} (zero : α) (grid : Array (Array α)) : Nat → Nat → α :=
  fun i j =>
    match grid[i]? with
    | some row => row.getD j zero
    | none => zero

def ratToJson (q : ℚ) : Json :=
  Json.mkObj [("num", Json.num q.num), ("den", Json.num (Int.ofNat q.den))]

def solveTropical (req : OracleReq) : Json :=
  let s := DGS.tropicalMinPlus
  let grid := buildDenseMatrix s req.n req.edges (fun num den =>
    DGS.TropicalVal.finite ((num : ℚ) / (den : ℚ)))
  let reduced := reduceTail s req.m req.n (gridToFn s.zero grid)
  let rows := (List.range req.m).map fun i =>
    Json.arr (((List.range req.m).map fun j =>
      match reduced i j with
      | .inf => Json.str "inf"
      | .finite q => ratToJson q).toArray)
  Json.mkObj [("values", Json.arr rows.toArray)]

def solveBoolean (req : OracleReq) : Json :=
  let s := DGS.booleanReachability
  let grid := buildDenseMatrix s req.n req.edges (fun num _ => num != 0)
  let reduced := reduceTail s req.m req.n (gridToFn s.zero grid)
  let rows := (List.range req.m).map fun i =>
    Json.arr (((List.range req.m).map fun j => Json.bool (reduced i j)).toArray)
  Json.mkObj [("values", Json.arr rows.toArray)]

def solveMarkov (req : OracleReq) : Json :=
  let s := DGS.exactRationalField
  let grid := buildDenseMatrix s req.n req.edges (fun num den => (num : ℚ) / (den : ℚ))
  let reduced := reduceTail s req.m req.n (gridToFn s.zero grid)
  let rows := (List.range req.m).map fun i =>
    Json.arr (((List.range req.m).map fun j => ratToJson (reduced i j)).toArray)
  Json.mkObj [("values", Json.arr rows.toArray)]

/--
Exact rational equilibrium linear Schur `S = A - B D⁻¹ C` via shifting `M_eq ↦ I - M_eq`:
since `(I - (I - M_eq)) = M_eq`, `star` on `I - M_eq` computes `(I - (I - D))⁻¹ = D⁻¹`,
and `I - (I - A + (-B) D⁻¹ (-C)) = A - B D⁻¹ C`!
-/
def solveLinearSchur (req : OracleReq) : Json :=
  let s := DGS.exactRationalField
  let grid := buildDenseMatrix s req.n req.edges (fun num den => (num : ℚ) / (den : ℚ))
  let mat := gridToFn s.zero grid
  -- Shift M -> I - M so that star(I - D) = (I - (I - D))⁻¹ = D⁻¹.
  let shifted : Nat → Nat → ℚ := fun i j => (if i == j then (1 : ℚ) else 0) - mat i j
  let reducedShifted := reduceTail s req.m req.n shifted
  -- Recover S = I - reducedShifted = A - B D⁻¹ C.
  let rows := (List.range req.m).map fun i =>
    Json.arr (((List.range req.m).map fun j =>
      let val := (if i == j then (1 : ℚ) else 0) - reducedShifted i j
      ratToJson val).toArray)
  Json.mkObj [("values", Json.arr rows.toArray)]

end DGS.Oracle

def main : IO Unit := do
  let stdin ← IO.getStdin
  let input ← stdin.readToEnd
  match Lean.Json.parse input with
  | .error err =>
    IO.eprintln s!"json parse error: {err}"
    IO.Process.exit 1
  | .ok j =>
    match DGS.Oracle.parseReq j with
    | .error err =>
      IO.eprintln s!"request parse error: {err}"
      IO.Process.exit 1
    | .ok req =>
      let out :=
        match req.semiring with
        | "tropical_min_plus" => DGS.Oracle.solveTropical req
        | "boolean" => DGS.Oracle.solveBoolean req
        | "markov_absorbing" => DGS.Oracle.solveMarkov req
        | "equilibrium_linear_schur" => DGS.Oracle.solveLinearSchur req
        | other => Json.mkObj [("error", Json.str s!"unsupported semiring: {other}")]
      IO.println out.compress

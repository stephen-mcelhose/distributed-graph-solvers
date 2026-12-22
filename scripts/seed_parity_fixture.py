"""Seed a cross-language SQLite parity fixture and reference JSON.

Creates a freshly migrated SQLite database (applying all migrations/000*.sql)
with deterministic datasets for all four SQL OperatorFamily values:
  - equilibrium_linear_schur
  - markov_absorbing
  - dag_path
  - tropical_min_plus (Experimental)

Writes a companion JSON file containing the exact Python reference reduced
boundary matrices (LAPACK for field operators, Floyd-Warshall for tropical;
+Inf encoded as null) so Go's sqliteadapter + StateReducer can assert
cell-by-cell parity.
"""

from __future__ import annotations

import json
import math
import sqlite3
import sys
from pathlib import Path

import numpy as np

from dgs.db.loader import SqliteMatrixRepository
from dgs.db.migrator import apply_migrations
from dgs.fixtures.generators import (
    generate_dag_dataset,
    generate_markov_chain_dataset,
    generate_sparse_fill_in_dataset,
    generate_tropical_dataset,
)
from dgs.solvers.operators import (
    reference_absorbing_reduction,
    reference_linear_schur,
    reference_tropical_min_plus,
)
from dgs.types import OperatorKind, SystemMatrixSpec


def _build_tropical_cost_matrix(spec: SystemMatrixSpec) -> np.ndarray:
    n = len(spec.all_nodes)
    idx_by_node = {node: idx for idx, node in enumerate(spec.all_nodes)}
    mat = np.full((n, n), np.inf, dtype=np.float64)
    for entry in spec.entries:
        r = idx_by_node[entry.row_idx]
        c = idx_by_node[entry.col_idx]
        mat[r, c] = min(mat[r, c], entry.cell_value)
    return mat


def _encode_matrix(mat: np.ndarray) -> list[list[float | None]]:
    return [[None if math.isinf(val) else float(val) for val in row] for row in mat.tolist()]


def main() -> None:
    if len(sys.argv) != 3:
        raise SystemExit("usage: seed_parity_fixture.py <db_path> <ref_json_path>")

    db_path = Path(sys.argv[1])
    ref_path = Path(sys.argv[2])
    if db_path.exists():
        db_path.unlink()
    db_path.parent.mkdir(parents=True, exist_ok=True)
    ref_path.parent.mkdir(parents=True, exist_ok=True)

    conn = sqlite3.connect(db_path)
    apply_migrations(conn)
    repo = SqliteMatrixRepository(conn)

    specs = [
        generate_sparse_fill_in_dataset(
            "parity_equilibrium_n12_m4",
            num_nodes=12,
            capturing_states=(1, 2, 3, 4),
            density=0.25,
            seed=42,
        ),
        generate_markov_chain_dataset(
            "parity_markov_n12_m4",
            num_nodes=12,
            capturing_states=(1, 2, 3, 4),
            seed=42,
        ),
        generate_dag_dataset(
            "parity_dag_n8_m3",
            num_nodes=8,
            capturing_states=(1, 2, 3),
            seed=42,
        ),
        generate_tropical_dataset(
            "parity_tropical_n12_m4",
            num_nodes=12,
            capturing_states=(1, 2, 3, 4),
            seed=42,
        ),
    ]

    references = []
    for spec in specs:
        repo.save_dataset(spec)
        ordered_nodes = spec.all_nodes
        cap_states = spec.capturing_states
        idx_by_node = {node: idx for idx, node in enumerate(ordered_nodes)}
        b_idx = tuple(idx_by_node[node] for node in cap_states)
        b_set = set(b_idx)
        i_idx = tuple(idx for idx in range(len(ordered_nodes)) if idx not in b_set)

        if spec.operator_kind == OperatorKind.LINEAR_SCHUR:
            full_mat = repo.load_matrix(spec.dataset_id, ordered_nodes)
            ref_mat = reference_linear_schur(full_mat, b_idx, i_idx)
        elif spec.operator_kind == OperatorKind.TROPICAL_MIN_PLUS:
            cost_mat = _build_tropical_cost_matrix(spec)
            ref_mat = reference_tropical_min_plus(cost_mat, b_idx, i_idx)
        else:
            full_mat = repo.load_matrix(spec.dataset_id, ordered_nodes)
            ref_mat = reference_absorbing_reduction(full_mat, b_idx, i_idx)

        references.append(
            {
                "dataset_id": spec.dataset_id,
                "operator_family": str(spec.operator_kind),
                "capturing_states": list(cap_states),
                "values": _encode_matrix(np.asarray(ref_mat, dtype=np.float64)),
            }
        )

    conn.close()
    ref_path.write_text(json.dumps(references, indent=2), encoding="utf-8")


if __name__ == "__main__":
    main()

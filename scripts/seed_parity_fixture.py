"""Seed a cross-language SQLite parity fixture and reference JSON.

Creates a freshly migrated SQLite database (applying all migrations/000*.sql)
with deterministic datasets for ALL 9 SQL OperatorKind values:
  - equilibrium_linear_schur
  - markov_absorbing
  - dag_path
  - tropical_min_plus
  - tropical_max_plus
  - bottleneck
  - sum_product
  - max_product
  - boolean

Writes a companion JSON file containing the exact SQLite/Python reference
reduced boundary matrices (+Inf encoded as "+Inf", -Inf encoded as "-Inf") so
Go's sqliteadapter + StateReducer / ReduceSemiringToCapturingStates can assert
cell-by-cell parity across every SQL operator family.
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
)
from dgs.solvers.sql_semiring import SQL_SEMIRING_KINDS, SqliteSemiringReducer
from dgs.types import EdgeEntry, OperatorKind, StorageMode, SystemMatrixSpec


def _encode_matrix(mat: np.ndarray) -> list[list[float | str]]:
    out: list[list[float | str]] = []
    for row in mat.tolist():
        encoded_row: list[float | str] = []
        for val in row:
            if math.isinf(val):
                encoded_row.append("+Inf" if val > 0 else "-Inf")
            else:
                encoded_row.append(float(val))
        out.append(encoded_row)
    return out


def _extra_semiring_specs() -> list[SystemMatrixSpec]:
    return [
        SystemMatrixSpec(
            dataset_id="parity_tropical_max_plus_n6_m2",
            all_nodes=(1, 2, 3, 4, 5, 6),
            capturing_states=(1, 6),
            entries=(
                EdgeEntry(1, 2, -2.0),
                EdgeEntry(2, 3, -3.0),
                EdgeEntry(3, 6, -1.0),
                EdgeEntry(1, 4, -1.5),
                EdgeEntry(4, 5, -2.0),
                EdgeEntry(5, 6, -1.0),
            ),
            storage_mode=StorageMode.SPARSE,
            operator_kind=OperatorKind.TROPICAL_MAX_PLUS,
        ),
        SystemMatrixSpec(
            dataset_id="parity_bottleneck_n6_m2",
            all_nodes=(1, 2, 3, 4, 5, 6),
            capturing_states=(1, 6),
            entries=(
                EdgeEntry(1, 2, 10.0),
                EdgeEntry(2, 3, 4.0),
                EdgeEntry(3, 6, 9.0),
                EdgeEntry(1, 4, 7.0),
                EdgeEntry(4, 5, 6.0),
                EdgeEntry(5, 6, 8.0),
            ),
            storage_mode=StorageMode.SPARSE,
            operator_kind=OperatorKind.BOTTLENECK,
        ),
        SystemMatrixSpec(
            dataset_id="parity_sum_product_n6_m2",
            all_nodes=(1, 2, 3, 4, 5, 6),
            capturing_states=(1, 6),
            entries=(
                EdgeEntry(1, 2, 0.5),
                EdgeEntry(2, 2, 0.2),
                EdgeEntry(2, 3, 0.3),
                EdgeEntry(3, 2, 0.25),
                EdgeEntry(3, 4, 0.4),
                EdgeEntry(4, 5, 0.3),
                EdgeEntry(5, 6, 0.6),
                EdgeEntry(2, 6, 0.3),
            ),
            storage_mode=StorageMode.SPARSE,
            operator_kind=OperatorKind.SUM_PRODUCT,
        ),
        SystemMatrixSpec(
            dataset_id="parity_max_product_n6_m2",
            all_nodes=(1, 2, 3, 4, 5, 6),
            capturing_states=(1, 6),
            entries=(
                EdgeEntry(1, 2, 0.9),
                EdgeEntry(2, 3, 0.8),
                EdgeEntry(3, 6, 0.7),
                EdgeEntry(1, 4, 0.6),
                EdgeEntry(4, 5, 0.9),
                EdgeEntry(5, 6, 0.9),
            ),
            storage_mode=StorageMode.SPARSE,
            operator_kind=OperatorKind.MAX_PRODUCT,
        ),
        SystemMatrixSpec(
            dataset_id="parity_boolean_n6_m2",
            all_nodes=(1, 2, 3, 4, 5, 6),
            capturing_states=(1, 6),
            entries=(
                EdgeEntry(1, 2, 1.0),
                EdgeEntry(2, 3, 1.0),
                EdgeEntry(3, 4, 1.0),
                EdgeEntry(4, 6, 1.0),
                EdgeEntry(5, 2, 1.0),
            ),
            storage_mode=StorageMode.SPARSE,
            operator_kind=OperatorKind.BOOLEAN,
        ),
    ]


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
    sql_semiring = SqliteSemiringReducer(conn)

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
        *_extra_semiring_specs(),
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
        elif spec.operator_kind in SQL_SEMIRING_KINDS:
            ref_mat = sql_semiring.reduce_to_capturing_states(
                spec.dataset_id, cap_states, spec.operator_kind
            ).reduced_matrix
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

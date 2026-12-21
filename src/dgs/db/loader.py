"""SQLite persistence adapter for loading, saving, and cleaning up system matrices."""

from __future__ import annotations

import re
import sqlite3
from typing import Protocol

import numpy as np

from dgs.types import DatasetID, FloatMatrix, NodeID, SystemMatrixSpec

_SAFE_IDENT_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")


class MatrixRepository(Protocol):
    def save_dataset(self, spec: SystemMatrixSpec) -> None: ...

    def load_matrix(
        self,
        dataset_id: DatasetID,
        ordered_nodes: tuple[NodeID, ...],
    ) -> FloatMatrix: ...

    def drop_intermediate_tables(self, table_names: list[str]) -> None: ...


class SqliteMatrixRepository:
    """SQLite implementation of MatrixRepository supporting sparse and dense storage."""

    def __init__(self, connection: sqlite3.Connection) -> None:
        self._connection = connection

    def save_dataset(self, spec: SystemMatrixSpec) -> None:
        if not spec.capturing_states:
            raise ValueError("capturing_states cannot be empty")

        with self._connection:
            self._connection.execute(
                "DELETE FROM matrix_datasets WHERE dataset_id = ?",
                (spec.dataset_id,),
            )
            self._connection.execute(
                """
                INSERT INTO matrix_datasets (
                    dataset_id, description, node_count, storage_mode, operator_kind, seed
                ) VALUES (?, ?, ?, ?, ?, ?)
                """,
                (
                    spec.dataset_id,
                    f"{spec.operator_kind.value} ({spec.storage_mode.value})",
                    len(spec.all_nodes),
                    spec.storage_mode.value,
                    spec.operator_kind.value,
                    spec.seed,
                ),
            )
            self._connection.executemany(
                """
                INSERT INTO dataset_capturing_states (dataset_id, position_idx, node_id)
                VALUES (?, ?, ?)
                """,
                [
                    (spec.dataset_id, pos, node_id)
                    for pos, node_id in enumerate(spec.capturing_states)
                ],
            )
            self._connection.executemany(
                """
                INSERT INTO system_matrix (dataset_id, row_idx, col_idx, cell_value)
                VALUES (?, ?, ?, ?)
                """,
                [
                    (spec.dataset_id, e.row_idx, e.col_idx, float(e.cell_value))
                    for e in spec.entries
                ],
            )

    def load_matrix(
        self,
        dataset_id: DatasetID,
        ordered_nodes: tuple[NodeID, ...],
    ) -> FloatMatrix:
        size = len(ordered_nodes)
        index_by_node = {node_id: idx for idx, node_id in enumerate(ordered_nodes)}
        matrix: FloatMatrix = np.zeros((size, size), dtype=np.float64)

        rows = self._connection.execute(
            """
            SELECT row_idx, col_idx, cell_value
            FROM system_matrix
            WHERE dataset_id = ?
            """,
            (dataset_id,),
        ).fetchall()

        for row_idx, col_idx, cell_value in rows:
            i = index_by_node.get(row_idx)
            j = index_by_node.get(col_idx)
            if i is not None and j is not None:
                matrix[i, j] = float(cell_value)

        return matrix

    def drop_intermediate_tables(self, table_names: list[str]) -> None:
        for name in table_names:
            if not _SAFE_IDENT_RE.match(name):
                raise ValueError(f"invalid table identifier: {name!r}")
        with self._connection:
            for name in table_names:
                self._connection.execute(f"DROP TABLE IF EXISTS {name}")

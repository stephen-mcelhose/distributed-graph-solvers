"""Clean-room relational SQLite Schur state-reduction solver (Layer 3).

Fixes v5 defects verified in tests/claims/:
- C-01: UNION ALL + GROUP BY preserves all sparse fill-in edges.
- C-02: COALESCE(MAX(...), 0.0) handles absent sparse pivot zeros cleanly.
- C-03: Supports both 2x2 and 1x1 passes for odd internal node counts.
- C-05: Projects output strictly in caller-specified capturing_states order.
- C-06: Scale-invariant 2x2 Frobenius condition number (Trick T-01).
- C-07: (I - M) pre/post shift for DAG & Markov reduction (Trick T-02).
- C-09: Drops every intermediate working table in a finally block.
"""

from __future__ import annotations

import math
import sqlite3
import time
from typing import Protocol

import numpy as np

from dgs.solvers.sql_semiring import SQL_SEMIRING_KINDS, SqliteSemiringReducer
from dgs.types import (
    DatasetID,
    FloatMatrix,
    NodeID,
    OperatorKind,
    ReductionResult,
)


class StateReducer(Protocol):
    def reduce_to_capturing_states(
        self,
        dataset_id: DatasetID,
        capturing_states: tuple[NodeID, ...],
        operator_kind: OperatorKind = OperatorKind.LINEAR_SCHUR,
    ) -> ReductionResult: ...


class SqliteSchurReducer:
    """Sparse-safe SQLite Schur state reducer with scale-invariant pivot checks."""

    def __init__(
        self,
        connection: sqlite3.Connection,
        max_condition_number: float = 1e12,
    ) -> None:
        self._connection = connection
        self._max_condition_number = max_condition_number

    def reduce_to_capturing_states(
        self,
        dataset_id: DatasetID,
        capturing_states: tuple[NodeID, ...],
        operator_kind: OperatorKind = OperatorKind.LINEAR_SCHUR,
    ) -> ReductionResult:
        if not capturing_states:
            raise ValueError("capturing_states cannot be empty")
        if len(set(capturing_states)) != len(capturing_states):
            raise ValueError("capturing_states cannot contain duplicates")
        if not isinstance(operator_kind, OperatorKind):
            raise TypeError(f"unsupported operator_kind: {operator_kind!r}")
        if operator_kind in SQL_SEMIRING_KINDS:
            return SqliteSemiringReducer(self._connection).reduce_to_capturing_states(
                dataset_id, capturing_states, operator_kind
            )

        use_i_minus_m_shift = operator_kind in (
            OperatorKind.DAG_PATH,
            OperatorKind.MARKOV_ABSORBING,
        )

        start = time.perf_counter()
        all_nodes = self._discover_nodes(dataset_id, capturing_states)
        capturing_set = set(capturing_states)
        eliminable = [n for n in all_nodes if n not in capturing_set]

        created_tables: list[str] = []
        passes = 0
        try:
            curr_table = "_dgs_work_0"
            created_tables.append(curr_table)
            self._init_working_table(curr_table, dataset_id, all_nodes, use_i_minus_m_shift)

            while eliminable:
                passes += 1
                next_table = f"_dgs_work_{passes}"
                created_tables.append(next_table)

                if len(eliminable) >= 2:
                    p1 = eliminable.pop()
                    p2 = eliminable.pop()
                    self._eliminate_2x2(curr_table, next_table, p1, p2)
                else:
                    p1 = eliminable.pop()
                    self._eliminate_1x1(curr_table, next_table, p1)

                self._connection.execute(f"DROP TABLE IF EXISTS temp.{curr_table}")
                curr_table = next_table

            reduced = self._read_boundary_matrix(curr_table, capturing_states)
            if use_i_minus_m_shift:
                reduced = np.eye(len(capturing_states), dtype=np.float64) - reduced
        finally:
            for tbl in created_tables:
                self._connection.execute(f"DROP TABLE IF EXISTS temp.{tbl}")

        elapsed_ms = (time.perf_counter() - start) * 1000.0
        return ReductionResult(
            dataset_id=dataset_id,
            capturing_states=capturing_states,
            reduced_matrix=reduced,
            elimination_passes=passes,
            elapsed_ms=elapsed_ms,
        )

    def _discover_nodes(
        self,
        dataset_id: DatasetID,
        capturing_states: tuple[NodeID, ...],
    ) -> list[NodeID]:
        rows = self._connection.execute(
            """
            SELECT row_idx FROM system_matrix WHERE dataset_id = ?
            UNION
            SELECT col_idx FROM system_matrix WHERE dataset_id = ?
            """,
            (dataset_id, dataset_id),
        ).fetchall()
        node_set = {int(r[0]) for r in rows} | set(capturing_states)
        return sorted(node_set)

    def _init_working_table(
        self,
        table_name: str,
        dataset_id: DatasetID,
        all_nodes: list[NodeID],
        use_i_minus_m_shift: bool,
    ) -> None:
        self._connection.execute(f"DROP TABLE IF EXISTS temp.{table_name}")
        self._connection.execute(
            f"""
            CREATE TEMP TABLE {table_name} (
                row_idx INTEGER NOT NULL,
                col_idx INTEGER NOT NULL,
                cell_value DOUBLE PRECISION NOT NULL,
                PRIMARY KEY (row_idx, col_idx)
            )
            """
        )
        sign = -1.0 if use_i_minus_m_shift else 1.0
        self._connection.execute(
            f"""
            INSERT INTO {table_name} (row_idx, col_idx, cell_value)
            SELECT row_idx, col_idx, cell_value * ?
            FROM system_matrix
            WHERE dataset_id = ? AND cell_value != 0.0
            """,
            (sign, dataset_id),
        )
        if use_i_minus_m_shift:
            self._connection.executemany(
                f"""
                INSERT INTO {table_name} (row_idx, col_idx, cell_value)
                VALUES (?, ?, 1.0)
                ON CONFLICT(row_idx, col_idx)
                DO UPDATE SET cell_value = cell_value + 1.0
                """,
                [(n, n) for n in all_nodes],
            )
        self._connection.execute(
            f"CREATE INDEX temp.idx_{table_name}_col ON {table_name} (col_idx, row_idx)"
        )

    def _eliminate_2x2(
        self,
        src_table: str,
        dest_table: str,
        p1: NodeID,
        p2: NodeID,
    ) -> None:
        row = self._connection.execute(
            f"""
            SELECT
                COALESCE(MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END), 0.0),
                COALESCE(MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END), 0.0),
                COALESCE(MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END), 0.0),
                COALESCE(MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END), 0.0)
            FROM {src_table}
            WHERE row_idx IN (?, ?) AND col_idx IN (?, ?)
            """,
            (p1, p1, p1, p2, p2, p1, p2, p2, p1, p2, p1, p2),
        ).fetchone()
        p00, p01, p10, p11 = (float(x) for x in row)
        if not (
            math.isfinite(p00) and math.isfinite(p01) and math.isfinite(p10) and math.isfinite(p11)
        ):
            raise ValueError(f"non-finite 2x2 pivot block ({p1}, {p2})")
        scale = max(abs(p00), abs(p01), abs(p10), abs(p11))
        if not (scale > 0.0 and math.isfinite(scale)):
            raise ValueError(f"ill-conditioned singular 2x2 pivot block ({p1}, {p2})")
        s00, s01, s10, s11 = p00 / scale, p01 / scale, p10 / scale, p11 / scale
        det_s = s00 * s11 - s01 * s10
        frob_sq_s = s00 * s00 + s01 * s01 + s10 * s10 + s11 * s11
        if not (abs(det_s) > 0.0):
            raise ValueError(f"ill-conditioned singular 2x2 pivot block ({p1}, {p2})")
        kappa_f = frob_sq_s / abs(det_s)
        if not (kappa_f <= self._max_condition_number):
            raise ValueError(
                f"ill-conditioned 2x2 pivot block ({p1}, {p2}): "
                f"kappa_F={kappa_f:.2e} > {self._max_condition_number:.2e}"
            )

        inv_scale = 1.0 / (scale * det_s)
        inv00 = s11 * inv_scale
        inv01 = -s01 * inv_scale
        inv10 = -s10 * inv_scale
        inv11 = s00 * inv_scale
        if not (
            math.isfinite(inv00)
            and math.isfinite(inv01)
            and math.isfinite(inv10)
            and math.isfinite(inv11)
        ):
            raise ValueError(f"overflow inverting 2x2 pivot block ({p1}, {p2})")

        self._connection.execute(f"DROP TABLE IF EXISTS temp.{dest_table}")
        self._connection.execute(
            f"""
            CREATE TEMP TABLE {dest_table} (
                row_idx INTEGER NOT NULL,
                col_idx INTEGER NOT NULL,
                cell_value DOUBLE PRECISION NOT NULL,
                PRIMARY KEY (row_idx, col_idx)
            )
            """
        )
        self._connection.execute(
            f"""
            INSERT INTO {dest_table} (row_idx, col_idx, cell_value)
            WITH combined AS (
                SELECT row_idx, col_idx, cell_value AS delta
                FROM {src_table}
                WHERE row_idx NOT IN (?, ?) AND col_idx NOT IN (?, ?)

                UNION ALL

                SELECT
                    inbound.row_idx AS row_idx,
                    outbound.col_idx AS col_idx,
                    -(
                        inbound.cell_value *
                        CASE
                            WHEN inbound.col_idx = ? AND outbound.row_idx = ? THEN ?
                            WHEN inbound.col_idx = ? AND outbound.row_idx = ? THEN ?
                            WHEN inbound.col_idx = ? AND outbound.row_idx = ? THEN ?
                            WHEN inbound.col_idx = ? AND outbound.row_idx = ? THEN ?
                        END *
                        outbound.cell_value
                    ) AS delta
                FROM {src_table} inbound
                JOIN {src_table} outbound
                    ON inbound.col_idx IN (?, ?)
                   AND outbound.row_idx IN (?, ?)
                WHERE inbound.row_idx NOT IN (?, ?)
                  AND outbound.col_idx NOT IN (?, ?)
            )
            SELECT row_idx, col_idx, SUM(delta) AS cell_value
            FROM combined
            GROUP BY row_idx, col_idx
            HAVING SUM(delta) != 0.0
            """,
            (
                p1,
                p2,
                p1,
                p2,
                p1,
                p1,
                inv00,
                p1,
                p2,
                inv01,
                p2,
                p1,
                inv10,
                p2,
                p2,
                inv11,
                p1,
                p2,
                p1,
                p2,
                p1,
                p2,
                p1,
                p2,
            ),
        )
        self._connection.execute(
            f"CREATE INDEX temp.idx_{dest_table}_col ON {dest_table} (col_idx, row_idx)"
        )

    def _eliminate_1x1(
        self,
        src_table: str,
        dest_table: str,
        p1: NodeID,
    ) -> None:
        row = self._connection.execute(
            f"""
            SELECT COALESCE(MAX(cell_value), 0.0)
            FROM {src_table}
            WHERE row_idx = ? AND col_idx = ?
            """,
            (p1, p1),
        ).fetchone()
        p00 = float(row[0])
        if not (math.isfinite(p00) and p00 != 0.0):
            raise ValueError(f"ill-conditioned singular 1x1 pivot ({p1})")
        inv00 = 1.0 / p00
        if not math.isfinite(inv00):
            raise ValueError(f"overflow inverting 1x1 pivot ({p1})")

        self._connection.execute(f"DROP TABLE IF EXISTS temp.{dest_table}")
        self._connection.execute(
            f"""
            CREATE TEMP TABLE {dest_table} (
                row_idx INTEGER NOT NULL,
                col_idx INTEGER NOT NULL,
                cell_value DOUBLE PRECISION NOT NULL,
                PRIMARY KEY (row_idx, col_idx)
            )
            """
        )
        self._connection.execute(
            f"""
            INSERT INTO {dest_table} (row_idx, col_idx, cell_value)
            WITH combined AS (
                SELECT row_idx, col_idx, cell_value AS delta
                FROM {src_table}
                WHERE row_idx != ? AND col_idx != ?

                UNION ALL

                SELECT
                    inbound.row_idx AS row_idx,
                    outbound.col_idx AS col_idx,
                    -(inbound.cell_value * ? * outbound.cell_value) AS delta
                FROM {src_table} inbound
                JOIN {src_table} outbound
                    ON inbound.col_idx = ? AND outbound.row_idx = ?
                WHERE inbound.row_idx != ? AND outbound.col_idx != ?
            )
            SELECT row_idx, col_idx, SUM(delta) AS cell_value
            FROM combined
            GROUP BY row_idx, col_idx
            HAVING SUM(delta) != 0.0
            """,
            (p1, p1, inv00, p1, p1, p1, p1),
        )
        self._connection.execute(
            f"CREATE INDEX temp.idx_{dest_table}_col ON {dest_table} (col_idx, row_idx)"
        )

    def _read_boundary_matrix(
        self,
        table_name: str,
        capturing_states: tuple[NodeID, ...],
    ) -> FloatMatrix:
        size = len(capturing_states)
        idx_by_node = {node: idx for idx, node in enumerate(capturing_states)}
        reduced: FloatMatrix = np.zeros((size, size), dtype=np.float64)
        rows = self._connection.execute(
            f"SELECT row_idx, col_idx, cell_value FROM {table_name}"
        ).fetchall()
        for r, c, val in rows:
            i = idx_by_node.get(r)
            j = idx_by_node.get(c)
            if i is not None and j is not None:
                reduced[i, j] = float(val)
        return reduced

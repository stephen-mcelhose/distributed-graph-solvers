"""Relational SQLite 2x2 + 1x1 Kleene-star semiring state reducer (Phase 8A).

Executes localized block eliminations S = A (+) (B (x) D* (x) C) directly inside
SQLite via JOIN ((x)) and GROUP BY ((+)) across all 6 scalar star-semirings:
  - tropical_min_plus  (min, +, +inf, 0.0)
  - tropical_max_plus  (max, +, -inf, 0.0)
  - bottleneck         (max, min, 0.0, +inf) over non-negative capacities
  - sum_product        (+, *, 0.0, 1.0)
  - max_product        (max, *, 0.0, 1.0) over [0, 1]
  - boolean            (or, and, 0.0, 1.0)

Delegates algebraic operations, pivot hazard guards, and exact non-idempotent
star_2x2 directly to dgs.solvers.semirings (single source of truth).

Verified Primary References:
  - SQLite Built-in Aggregate Functions (MIN, MAX, SUM):
    https://www.sqlite.org/lang_aggfunc.html
  - SQLite Multi-Argument Scalar min(X, Y, ...):
    https://www.sqlite.org/lang_corefunc.html#min_multi
  - SQLite WITH Common Table Expressions:
    https://www.sqlite.org/lang_with.html
  - SQLite CREATE TEMP TABLE (connection-isolated working tables):
    https://www.sqlite.org/lang_createtable.html
  - Green, Karvounarakis, & Tannen (PODS 2007), Provenance Semirings:
    https://web.cs.ucdavis.edu/~green/papers/pods07.pdf
  - Tarjan (JACM 1981), A Unified Approach to Path Problems:
    https://collaborate.princeton.edu/en/publications/a-unified-approach-to-path-problems
"""

from __future__ import annotations

import math
import sqlite3
import time
from dataclasses import dataclass

import numpy as np

from dgs.solvers.semirings import (
    BooleanSemiring,
    Bottleneck,
    MaxProduct,
    StarSemiring,
    SumProduct,
    TropicalMaxPlus,
    TropicalMinPlus,
    star_2x2,
)
from dgs.types import DatasetID, FloatMatrix, NodeID, OperatorKind, ReductionResult

SQL_SEMIRING_KINDS: frozenset[OperatorKind] = frozenset(
    {
        OperatorKind.TROPICAL_MIN_PLUS,
        OperatorKind.TROPICAL_MAX_PLUS,
        OperatorKind.BOTTLENECK,
        OperatorKind.SUM_PRODUCT,
        OperatorKind.MAX_PRODUCT,
        OperatorKind.BOOLEAN,
    }
)


@dataclass(frozen=True, slots=True)
class _SqlBinding:
    kind: OperatorKind
    semiring: StarSemiring
    sql_agg: str


_BINDINGS: dict[OperatorKind, _SqlBinding] = {
    OperatorKind.TROPICAL_MIN_PLUS: _SqlBinding(
        OperatorKind.TROPICAL_MIN_PLUS, TropicalMinPlus(), "MIN"
    ),
    OperatorKind.TROPICAL_MAX_PLUS: _SqlBinding(
        OperatorKind.TROPICAL_MAX_PLUS, TropicalMaxPlus(), "MAX"
    ),
    OperatorKind.BOTTLENECK: _SqlBinding(OperatorKind.BOTTLENECK, Bottleneck(), "MAX"),
    OperatorKind.SUM_PRODUCT: _SqlBinding(OperatorKind.SUM_PRODUCT, SumProduct(), "SUM"),
    OperatorKind.MAX_PRODUCT: _SqlBinding(OperatorKind.MAX_PRODUCT, MaxProduct(), "MAX"),
    OperatorKind.BOOLEAN: _SqlBinding(OperatorKind.BOOLEAN, BooleanSemiring(), "MAX"),
}


class SqliteSemiringReducer:
    """Relational SQLite 2x2 + 1x1 Kleene-star reducer across scalar star-semirings.

    Uses connection-isolated TEMP tables and never commits caller transactions.
    """

    def __init__(self, connection: sqlite3.Connection) -> None:
        self._connection = connection

    def reduce_to_capturing_states(
        self,
        dataset_id: DatasetID,
        capturing_states: tuple[NodeID, ...],
        operator_kind: OperatorKind,
    ) -> ReductionResult:
        if not capturing_states:
            raise ValueError("capturing_states cannot be empty")
        if len(set(capturing_states)) != len(capturing_states):
            raise ValueError("capturing_states cannot contain duplicate node IDs")
        binding = _BINDINGS.get(operator_kind)
        if binding is None:
            raise ValueError(f"unsupported SQL semiring operator_kind: {operator_kind}")

        self._validate_dataset_header(dataset_id, operator_kind)

        start = time.perf_counter()
        all_nodes = self._discover_nodes(dataset_id, capturing_states)
        capturing_set = set(capturing_states)
        eliminable = [n for n in all_nodes if n not in capturing_set]

        created_tables: list[str] = []
        passes = 0
        try:
            curr_table = "_dgs_sr_work_0"
            created_tables.append(curr_table)
            self._init_working_table(curr_table, dataset_id, binding)

            while eliminable:
                passes += 1
                next_table = f"_dgs_sr_work_{passes}"
                created_tables.append(next_table)

                if len(eliminable) >= 2:
                    p1 = eliminable.pop()
                    p2 = eliminable.pop()
                    self._eliminate_2x2(curr_table, next_table, p1, p2, binding)
                else:
                    p1 = eliminable.pop()
                    self._eliminate_1x1(curr_table, next_table, p1, binding)

                self._connection.execute(f"DROP TABLE IF EXISTS temp.{curr_table}")
                curr_table = next_table

            reduced = self._read_boundary_matrix(curr_table, capturing_states, binding)
            elapsed_ms = (time.perf_counter() - start) * 1000.0
            return ReductionResult(
                dataset_id=dataset_id,
                capturing_states=capturing_states,
                reduced_matrix=reduced,
                elimination_passes=passes,
                elapsed_ms=elapsed_ms,
            )
        finally:
            for tbl in created_tables:
                self._connection.execute(f"DROP TABLE IF EXISTS temp.{tbl}")

    def _validate_dataset_header(
        self,
        dataset_id: DatasetID,
        operator_kind: OperatorKind,
    ) -> None:
        row = self._connection.execute(
            "SELECT operator_kind FROM matrix_datasets WHERE dataset_id = ?",
            (dataset_id,),
        ).fetchone()
        if row is None:
            raise ValueError(f"dataset {dataset_id!r} not found in matrix_datasets")
        stored_kind = str(row[0])
        if stored_kind != str(operator_kind):
            raise ValueError(
                f"dataset {dataset_id!r} has operator_kind {stored_kind!r}, "
                f"expected {str(operator_kind)!r}"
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
        return sorted({int(r[0]) for r in rows} | set(capturing_states))

    def _init_working_table(
        self,
        table_name: str,
        dataset_id: DatasetID,
        binding: _SqlBinding,
    ) -> None:
        rows = self._connection.execute(
            "SELECT row_idx, col_idx, cell_value FROM system_matrix WHERE dataset_id = ?",
            (dataset_id,),
        ).fetchall()

        sr = binding.semiring
        valid_rows: list[tuple[int, int, float]] = []
        for r_raw, c_raw, v_raw in rows:
            r, c, v = int(r_raw), int(c_raw), float(v_raw)
            if not math.isfinite(v):
                raise ValueError(f"edge ({r} -> {c}) weight must be finite, got {v}")
            sr.check_edge(r, c, v)
            if binding.kind is OperatorKind.BOOLEAN:
                if v != 0.0:
                    valid_rows.append((r, c, 1.0))
            elif sr.zero == 0.0:
                if v != 0.0:
                    valid_rows.append((r, c, v))
            else:
                valid_rows.append((r, c, v))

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
        self._connection.executemany(
            f"INSERT INTO temp.{table_name} (row_idx, col_idx, cell_value) VALUES (?, ?, ?)",
            valid_rows,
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
        binding: _SqlBinding,
    ) -> None:
        row = self._connection.execute(
            f"""
            SELECT
                MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END),
                MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END),
                MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END),
                MAX(CASE WHEN row_idx = ? AND col_idx = ? THEN cell_value END)
            FROM temp.{src_table}
            WHERE row_idx IN (?, ?) AND col_idx IN (?, ?)
            """,
            (p1, p1, p1, p2, p2, p1, p2, p2, p1, p2, p1, p2),
        ).fetchone()
        sr = binding.semiring
        p00, p01, p10, p11 = (sr.zero if x is None else float(x) for x in row)
        sr.check_pair(p1, p2, p00, p01, p10, p11)
        s00, s01, s10, s11 = star_2x2(sr, p00, p01, p10, p11)

        pivot_rows = [(p1, p1, s00), (p1, p2, s01), (p2, p1, s10), (p2, p2, s11)]
        self._apply_relational_update(src_table, dest_table, (p1, p2), pivot_rows, binding)

    def _eliminate_1x1(
        self,
        src_table: str,
        dest_table: str,
        p1: NodeID,
        binding: _SqlBinding,
    ) -> None:
        row = self._connection.execute(
            f"""
            SELECT MAX(cell_value)
            FROM temp.{src_table}
            WHERE row_idx = ? AND col_idx = ?
            """,
            (p1, p1),
        ).fetchone()
        sr = binding.semiring
        p00 = sr.zero if row[0] is None else float(row[0])
        sr.check_scalar(p1, p00)
        s00 = sr.star(p00)
        self._apply_relational_update(src_table, dest_table, (p1,), [(p1, p1, s00)], binding)

    def _apply_relational_update(
        self,
        src_table: str,
        dest_table: str,
        pivots: tuple[NodeID, ...],
        pivot_star: list[tuple[NodeID, NodeID, float]],
        binding: _SqlBinding,
    ) -> None:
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

        sr = binding.semiring
        active_star = [(r, c, v) for (r, c, v) in pivot_star if v != sr.zero]
        placeholders = ",".join("?" for _ in pivots)

        if not active_star:
            self._connection.execute(
                f"""
                INSERT INTO temp.{dest_table} (row_idx, col_idx, cell_value)
                SELECT row_idx, col_idx, cell_value
                FROM temp.{src_table}
                WHERE row_idx NOT IN ({placeholders}) AND col_idx NOT IN ({placeholders})
                """,
                (*pivots, *pivots),
            )
            self._connection.execute(
                f"CREATE INDEX temp.idx_{dest_table}_col ON {dest_table} (col_idx, row_idx)"
            )
            return

        star_cte_parts: list[str] = []
        star_params: list[object] = []
        for r, c, v in active_star:
            val_param: float | None = None if (math.isinf(v) and v > 0) else v
            star_cte_parts.append("SELECT ? AS p_row, ? AS p_col, ? AS d_star")
            star_params.extend([r, c, val_param])
        star_cte = " UNION ALL ".join(star_cte_parts)

        times_expr = self._sql_times_expr(binding.kind)
        having_clause = (
            f"HAVING {binding.sql_agg}(delta) != 0.0" if sr.zero == 0.0 else ""
        )

        self._connection.execute(
            f"""
            INSERT INTO temp.{dest_table} (row_idx, col_idx, cell_value)
            WITH d_star_tbl AS (
                {star_cte}
            ),
            combined AS (
                SELECT row_idx, col_idx, cell_value AS delta
                FROM temp.{src_table}
                WHERE row_idx NOT IN ({placeholders}) AND col_idx NOT IN ({placeholders})

                UNION ALL

                SELECT
                    inbound.row_idx AS row_idx,
                    outbound.col_idx AS col_idx,
                    {times_expr} AS delta
                FROM temp.{src_table} inbound
                JOIN d_star_tbl ds
                    ON inbound.col_idx = ds.p_row
                JOIN temp.{src_table} outbound
                    ON outbound.row_idx = ds.p_col
                WHERE inbound.row_idx NOT IN ({placeholders})
                  AND outbound.col_idx NOT IN ({placeholders})
            )
            SELECT row_idx, col_idx, {binding.sql_agg}(delta) AS cell_value
            FROM combined
            WHERE delta IS NOT NULL
            GROUP BY row_idx, col_idx
            {having_clause}
            """,
            (*star_params, *pivots, *pivots, *pivots, *pivots),
        )
        self._connection.execute(
            f"CREATE INDEX temp.idx_{dest_table}_col ON {dest_table} (col_idx, row_idx)"
        )

    @staticmethod
    def _sql_times_expr(kind: OperatorKind) -> str:
        if kind in (OperatorKind.TROPICAL_MIN_PLUS, OperatorKind.TROPICAL_MAX_PLUS):
            return "(inbound.cell_value + ds.d_star + outbound.cell_value)"
        if kind is OperatorKind.BOTTLENECK:
            return (
                "CASE WHEN ds.d_star IS NULL "
                "THEN MIN(inbound.cell_value, outbound.cell_value) "
                "ELSE MIN(inbound.cell_value, ds.d_star, outbound.cell_value) END"
            )
        if kind is OperatorKind.BOOLEAN:
            return "1.0"
        return "(inbound.cell_value * ds.d_star * outbound.cell_value)"

    def _read_boundary_matrix(
        self,
        table_name: str,
        capturing_states: tuple[NodeID, ...],
        binding: _SqlBinding,
    ) -> FloatMatrix:
        size = len(capturing_states)
        idx_by_node = {node: idx for idx, node in enumerate(capturing_states)}
        reduced: FloatMatrix = np.full((size, size), binding.semiring.zero, dtype=np.float64)
        rows = self._connection.execute(
            f"SELECT row_idx, col_idx, cell_value FROM temp.{table_name}"
        ).fetchall()
        for r, c, val in rows:
            i = idx_by_node.get(r)
            j = idx_by_node.get(c)
            if i is not None and j is not None:
                reduced[i, j] = float(val)
        return reduced

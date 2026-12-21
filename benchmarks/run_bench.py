"""Honest SQL vs. LAPACK state-reduction benchmark runner (full I/O included)."""

from __future__ import annotations

import sqlite3
import sys
import time
import uuid
from dataclasses import dataclass
from pathlib import Path

import numpy as np

from dgs.db.loader import SqliteMatrixRepository
from dgs.solvers.operators import reference_absorbing_reduction, reference_linear_schur
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.types import OperatorKind


@dataclass(frozen=True, slots=True)
class BenchmarkRow:
    dataset_id: str
    storage_mode: str
    operator_kind: str
    node_count: int
    capturing_count: int
    nonzeros: int
    sql_median_ms: float
    sql_p95_ms: float
    db_read_lapack_median_ms: float
    pure_lapack_median_ms: float
    sql_vs_db_lapack_ratio: float
    max_abs_err: float


def run_benchmarks(db_path: Path, repeats: int = 3) -> list[BenchmarkRow]:
    """Benchmark every seeded dataset in db_path against LAPACK baselines."""
    conn = sqlite3.connect(db_path)
    try:
        repo = SqliteMatrixRepository(conn)
        reducer = SqliteSchurReducer(conn)

        datasets = conn.execute(
            """
            SELECT dataset_id, node_count, storage_mode, operator_kind
            FROM matrix_datasets
            ORDER BY storage_mode, operator_kind, node_count
            """
        ).fetchall()

        results: list[BenchmarkRow] = []
        for dataset_id, node_count, storage_mode, op_kind_str in datasets:
            op_kind = OperatorKind(op_kind_str)
            cap_rows = conn.execute(
                """
                SELECT node_id FROM dataset_capturing_states
                WHERE dataset_id = ?
                ORDER BY position_idx
                """,
                (dataset_id,),
            ).fetchall()
            cap = tuple(int(r[0]) for r in cap_rows)
            all_nodes = tuple(range(1, int(node_count) + 1))
            nonzeros = int(
                conn.execute(
                    "SELECT COUNT(*) FROM system_matrix WHERE dataset_id = ?",
                    (dataset_id,),
                ).fetchone()[0]
            )

            cap_set = set(cap)
            idx_by_node = {n: i for i, n in enumerate(all_nodes)}
            b_idx = tuple(idx_by_node[n] for n in cap)
            i_idx = tuple(idx_by_node[n] for n in all_nodes if n not in cap_set)

            sql_times: list[float] = []
            db_lapack_times: list[float] = []
            pure_lapack_times: list[float] = []
            max_err = 0.0
            passes = 0

            for _ in range(repeats):
                sql_res = reducer.reduce_to_capturing_states(dataset_id, cap, op_kind)
                sql_times.append(sql_res.elapsed_ms)
                passes = sql_res.elimination_passes

                t0 = time.perf_counter()
                full = repo.load_matrix(dataset_id, all_nodes)
                t_read = time.perf_counter()
                if op_kind is OperatorKind.LINEAR_SCHUR:
                    s_ref = reference_linear_schur(full, b_idx, i_idx)
                else:
                    s_ref = reference_absorbing_reduction(full, b_idx, i_idx)
                t_end = time.perf_counter()

                db_lapack_times.append((t_end - t0) * 1000.0)
                pure_lapack_times.append((t_end - t_read) * 1000.0)
                max_err = max(max_err, float(np.max(np.abs(sql_res.reduced_matrix - s_ref))))

            sql_med = float(np.median(sql_times))
            sql_p95 = float(np.percentile(sql_times, 95))
            db_lapack_med = float(np.median(db_lapack_times))
            pure_lapack_med = float(np.median(pure_lapack_times))
            ratio = sql_med / db_lapack_med if db_lapack_med > 0 else float("inf")

            with conn:
                conn.execute(
                    """
                    INSERT INTO reduction_runs (
                        run_id, dataset_id, solver_name, elimination_passes, elapsed_ms, max_abs_error
                    ) VALUES (?, ?, ?, ?, ?, ?)
                    """,
                    (
                        str(uuid.uuid4()),
                        dataset_id,
                        "SqliteSchurReducer",
                        passes,
                        sql_med,
                        max_err,
                    ),
                )

            results.append(
                BenchmarkRow(
                    dataset_id=dataset_id,
                    storage_mode=storage_mode,
                    operator_kind=op_kind_str,
                    node_count=int(node_count),
                    capturing_count=len(cap),
                    nonzeros=nonzeros,
                    sql_median_ms=sql_med,
                    sql_p95_ms=sql_p95,
                    db_read_lapack_median_ms=db_lapack_med,
                    pure_lapack_median_ms=pure_lapack_med,
                    sql_vs_db_lapack_ratio=ratio,
                    max_abs_err=max_err,
                )
            )
        return results
    finally:
        conn.close()


def _print_table(rows: list[BenchmarkRow]) -> None:
    header = (
        f"{'dataset_id':<24} {'N':>4} {'M':>3} {'nnz':>6} "
        f"{'SQL med(ms)':>11} {'SQL p95(ms)':>11} {'DB+LAP(ms)':>10} "
        f"{'LAP(ms)':>8} {'Ratio':>7} {'max_err':>10}"
    )
    print(header)
    print("-" * len(header))
    for r in rows:
        print(
            f"{r.dataset_id:<24} {r.node_count:>4} {r.capturing_count:>3} {r.nonzeros:>6} "
            f"{r.sql_median_ms:>11.2f} {r.sql_p95_ms:>11.2f} {r.db_read_lapack_median_ms:>10.3f} "
            f"{r.pure_lapack_median_ms:>8.3f} {r.sql_vs_db_lapack_ratio:>6.1f}x {r.max_abs_err:>10.2e}"
        )


if __name__ == "__main__":
    target = Path(sys.argv[1]) if len(sys.argv) > 1 else Path("data/dgs.db")
    bench_rows = run_benchmarks(target)
    _print_table(bench_rows)

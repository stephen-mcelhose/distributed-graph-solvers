"""Honest SQL vs. LAPACK/SciPy state-reduction benchmark runner (full I/O & cleanup included).

Measures end-to-end SQLite reduction (including intermediate table cleanup and
WAL commit), DB-read + LAPACK, pure LAPACK (DGESV), and optional SciPy Cholesky
/ sparse LU baselines with explicit warmup, sub-ms batching, multi-sample
percentiles (median, IQR, p95, p99), and full environment/PRAGMA metadata.
"""

from __future__ import annotations

import argparse
import json
import os
import platform
import sqlite3
import subprocess
import sys
import time
import uuid
from collections.abc import Callable
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Any

import numpy as np

from dgs.db.loader import SqliteMatrixRepository
from dgs.solvers.operators import reference_absorbing_reduction, reference_linear_schur
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.types import OperatorKind

try:
    import scipy
    import scipy.linalg
    import scipy.sparse
    import scipy.sparse.linalg

    _HAS_SCIPY = True
except ImportError:
    _HAS_SCIPY = False


@dataclass(frozen=True, slots=True)
class BenchmarkRow:
    dataset_id: str
    storage_mode: str
    operator_kind: str
    node_count: int
    capturing_count: int
    nonzeros: int
    repeats: int
    sql_median_ms: float
    sql_iqr_ms: float
    sql_p95_ms: float
    sql_p99_ms: float
    db_read_lapack_median_ms: float
    db_read_lapack_iqr_ms: float
    pure_lapack_median_ms: float
    pure_lapack_iqr_ms: float
    pure_scipy_median_ms: float | None
    sql_vs_db_lapack_ratio: float
    max_abs_err: float


def _time_batched_ms(fn: Callable[[], Any], min_sample_ms: float = 5.0) -> float:
    """Measure one sample of fn(), batching sub-millisecond calls to reduce timer noise."""
    t0 = time.perf_counter()
    fn()
    first_ms = (time.perf_counter() - t0) * 1000.0
    if first_ms >= min_sample_ms:
        return first_ms
    iters = max(2, int(min_sample_ms / max(first_ms, 1e-4)))
    t1 = time.perf_counter()
    for _ in range(iters):
        fn()
    return ((time.perf_counter() - t1) * 1000.0) / iters


def _iqr(samples: list[float]) -> float:
    return float(np.percentile(samples, 75) - np.percentile(samples, 25))


def _scipy_schur(
    full: np.ndarray,
    b_idx: tuple[int, ...],
    i_idx: tuple[int, ...],
    op_kind: OperatorKind,
    storage_mode: str,
) -> np.ndarray:
    a = full[np.ix_(b_idx, b_idx)]
    if not i_idx:
        return a.copy()
    b = full[np.ix_(b_idx, i_idx)]
    c = full[np.ix_(i_idx, b_idx)]
    d = full[np.ix_(i_idx, i_idx)]

    if op_kind is OperatorKind.LINEAR_SCHUR:
        if storage_mode == "sparse":
            d_csc = scipy.sparse.csc_matrix(d)
            solved = scipy.sparse.linalg.spsolve(d_csc, c)
            return np.asarray(a - b @ solved, dtype=np.float64)
        solved = scipy.linalg.solve(d, c, assume_a="pos")
        return np.asarray(a - b @ solved, dtype=np.float64)

    eye_minus_d = np.eye(len(i_idx), dtype=np.float64) - d
    if storage_mode == "sparse":
        solved = scipy.sparse.linalg.spsolve(scipy.sparse.csc_matrix(eye_minus_d), c)
        return np.asarray(a + b @ solved, dtype=np.float64)
    solved = scipy.linalg.solve(eye_minus_d, c)
    return np.asarray(a + b @ solved, dtype=np.float64)


def collect_env_metadata(conn: sqlite3.Connection, repeats: int, warmup: int) -> dict[str, Any]:
    """Capture host, library, SQLite PRAGMA, and git SHA metadata for reproducibility."""
    git_sha = "unknown"
    try:
        git_sha = (
            subprocess.check_output(["git", "rev-parse", "--short", "HEAD"], text=True).strip()
        )
    except (OSError, subprocess.SubprocessError):
        pass

    pragmas = {}
    for name in ("journal_mode", "synchronous", "cache_size", "temp_store"):
        row = conn.execute(f"PRAGMA {name}").fetchone()
        pragmas[name] = row[0] if row else None

    return {
        "platform": platform.platform(),
        "machine": platform.machine(),
        "processor": platform.processor(),
        "python_version": platform.python_version(),
        "numpy_version": np.__version__,
        "scipy_version": scipy.__version__ if _HAS_SCIPY else None,
        "sqlite_version": sqlite3.sqlite_version,
        "sqlite_pragmas": pragmas,
        "blas_threads_env": {
            "OMP_NUM_THREADS": os.environ.get("OMP_NUM_THREADS"),
            "OPENBLAS_NUM_THREADS": os.environ.get("OPENBLAS_NUM_THREADS"),
            "VECLIB_MAXIMUM_THREADS": os.environ.get("VECLIB_MAXIMUM_THREADS"),
        },
        "git_sha": git_sha,
        "repeats": repeats,
        "warmup": warmup,
    }


def run_benchmarks(
    db_path: Path,
    repeats: int = 5,
    warmup: int = 2,
    record_runs: bool = True,
) -> tuple[dict[str, Any], list[BenchmarkRow]]:
    """Benchmark every seeded dataset in db_path without mutating DB mid-loop."""
    if repeats < 1:
        raise ValueError(f"repeats must be >= 1, got {repeats}")
    if warmup < 0:
        raise ValueError(f"warmup must be >= 0, got {warmup}")

    conn = sqlite3.connect(db_path)
    try:
        metadata = collect_env_metadata(conn, repeats=repeats, warmup=warmup)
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
        pending_inserts: list[tuple[str, str, str, int, float, float]] = []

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

            preloaded = repo.load_matrix(dataset_id, all_nodes)

            def _run_lapack(mat: np.ndarray) -> np.ndarray:
                if op_kind is OperatorKind.LINEAR_SCHUR:
                    return reference_linear_schur(mat, b_idx, i_idx)
                return reference_absorbing_reduction(mat, b_idx, i_idx)

            # Warmup (untimed).
            s_ref = _run_lapack(preloaded)
            passes = 0
            max_err = 0.0
            for _ in range(warmup):
                w_res = reducer.reduce_to_capturing_states(dataset_id, cap, op_kind)
                passes = w_res.elimination_passes
                max_err = max(max_err, float(np.max(np.abs(w_res.reduced_matrix - s_ref))))
                _run_lapack(repo.load_matrix(dataset_id, all_nodes))
                if _HAS_SCIPY:
                    _scipy_schur(preloaded, b_idx, i_idx, op_kind, storage_mode)

            sql_times: list[float] = []
            db_lapack_times: list[float] = []
            pure_lapack_times: list[float] = []
            pure_scipy_times: list[float] = []

            for _ in range(repeats):
                # External wall-clock wraps cleanup + commit() honestly.
                t0 = time.perf_counter()
                sql_res = reducer.reduce_to_capturing_states(dataset_id, cap, op_kind)
                sql_times.append((time.perf_counter() - t0) * 1000.0)
                passes = sql_res.elimination_passes
                max_err = max(max_err, float(np.max(np.abs(sql_res.reduced_matrix - s_ref))))

                db_lapack_times.append(
                    _time_batched_ms(lambda: _run_lapack(repo.load_matrix(dataset_id, all_nodes)))
                )
                pure_lapack_times.append(_time_batched_ms(lambda: _run_lapack(preloaded)))
                if _HAS_SCIPY:
                    pure_scipy_times.append(
                        _time_batched_ms(
                            lambda: _scipy_schur(preloaded, b_idx, i_idx, op_kind, storage_mode)
                        )
                    )

            sql_med = float(np.median(sql_times))
            db_lap_med = float(np.median(db_lapack_times))
            pure_lap_med = float(np.median(pure_lapack_times))
            pure_scipy_med = float(np.median(pure_scipy_times)) if pure_scipy_times else None
            ratio = sql_med / db_lap_med if db_lap_med > 0 else float("inf")

            pending_inserts.append(
                (str(uuid.uuid4()), dataset_id, "SqliteSchurReducer", passes, sql_med, max_err)
            )
            results.append(
                BenchmarkRow(
                    dataset_id=dataset_id,
                    storage_mode=storage_mode,
                    operator_kind=op_kind_str,
                    node_count=int(node_count),
                    capturing_count=len(cap),
                    nonzeros=nonzeros,
                    repeats=repeats,
                    sql_median_ms=sql_med,
                    sql_iqr_ms=_iqr(sql_times),
                    sql_p95_ms=float(np.percentile(sql_times, 95)),
                    sql_p99_ms=float(np.percentile(sql_times, 99)),
                    db_read_lapack_median_ms=db_lap_med,
                    db_read_lapack_iqr_ms=_iqr(db_lapack_times),
                    pure_lapack_median_ms=pure_lap_med,
                    pure_lapack_iqr_ms=_iqr(pure_lapack_times),
                    pure_scipy_median_ms=pure_scipy_med,
                    sql_vs_db_lapack_ratio=ratio,
                    max_abs_err=max_err,
                )
            )

        # Persist run summaries only AFTER all benchmark timings complete.
        if record_runs and pending_inserts:
            with conn:
                conn.executemany(
                    """
                    INSERT INTO reduction_runs (
                        run_id, dataset_id, solver_name,
                        elimination_passes, elapsed_ms, max_abs_error
                    ) VALUES (?, ?, ?, ?, ?, ?)
                    """,
                    pending_inserts,
                )

        return metadata, results
    finally:
        conn.close()


def _print_table(metadata: dict[str, Any], rows: list[BenchmarkRow]) -> None:
    print(
        f"# host={metadata['machine']} py={metadata['python_version']} "
        f"np={metadata['numpy_version']} scipy={metadata['scipy_version']} "
        f"sqlite={metadata['sqlite_version']} sha={metadata['git_sha']} "
        f"repeats={metadata['repeats']} warmup={metadata['warmup']} "
        f"pragmas={metadata['sqlite_pragmas']}"
    )
    header = (
        f"{'dataset_id':<24} {'N':>4} {'M':>3} {'nnz':>6} "
        f"{'SQL med':>9} {'SQL IQR':>8} {'SQL p95':>9} {'DB+LAP':>8} "
        f"{'LAP':>7} {'SciPy':>7} {'Ratio':>7} {'max_err':>10}"
    )
    print(header)
    print("-" * len(header))
    for r in rows:
        sp_str = (
            f"{r.pure_scipy_median_ms:>7.3f}" if r.pure_scipy_median_ms is not None else "    n/a"
        )
        print(
            f"{r.dataset_id:<24} {r.node_count:>4} {r.capturing_count:>3} {r.nonzeros:>6} "
            f"{r.sql_median_ms:>9.2f} {r.sql_iqr_ms:>8.2f} {r.sql_p95_ms:>9.2f} "
            f"{r.db_read_lapack_median_ms:>8.3f} {r.pure_lapack_median_ms:>7.3f} "
            f"{sp_str} {r.sql_vs_db_lapack_ratio:>6.1f}x {r.max_abs_err:>10.2e}"
        )


def main() -> None:
    parser = argparse.ArgumentParser(description="Honest SQL vs. LAPACK/SciPy benchmark runner.")
    parser.add_argument("db_path", nargs="?", default="data/dgs.db", type=Path)
    parser.add_argument("--repeats", type=int, default=5)
    parser.add_argument("--warmup", type=int, default=2)
    parser.add_argument("--no-record", action="store_true")
    parser.add_argument("--json", action="store_true", dest="as_json")
    parser.add_argument("--output", type=Path, default=None)
    args = parser.parse_args()

    metadata, bench_rows = run_benchmarks(
        args.db_path,
        repeats=args.repeats,
        warmup=args.warmup,
        record_runs=not args.no_record,
    )
    payload = {"metadata": metadata, "rows": [asdict(r) for r in bench_rows]}
    if args.output is not None:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(json.dumps(payload, indent=2), encoding="utf-8")
    if args.as_json:
        print(json.dumps(payload, indent=2))
    else:
        _print_table(metadata, bench_rows)


if __name__ == "__main__":
    main()

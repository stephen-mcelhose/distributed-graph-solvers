"""Honest SQL vs. LAPACK/SciPy state-reduction benchmark runner (full I/O & cleanup included).

Measures end-to-end SQLite reduction (including intermediate table cleanup and
WAL commit), DB-read + LAPACK, pure LAPACK (DGESV), and pure SciPy (dense
Cholesky / pre-built CSC sparse LU) baselines with:
  - explicit untimed warmup,
  - once-per-engine fixed-iteration sub-ms batching (>= 200 ms default),
  - enforced finite numerical parity (<= 1e-9, never swallowing NaN) on every solver,
  - enforced & logged SQLite PRAGMAs + optional --cold-cache fresh-connection mode,
  - uniform median, IQR, p95, p99, seeded 95% bootstrap CIs, and raw sample arrays,
  - full host/BLAS/SQLite/git provenance metadata.
"""

from __future__ import annotations

import argparse
import json
import math
import os
import platform
import sqlite3
import subprocess
import time
import uuid
from collections.abc import Callable
from dataclasses import asdict, dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import numpy as np
import scipy
import scipy.linalg
import scipy.sparse
import scipy.sparse.linalg

from dgs.db.loader import SqliteMatrixRepository
from dgs.solvers.operators import reference_absorbing_reduction, reference_linear_schur
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.types import OperatorKind

_BLAS_ENV_KEYS = (
    "OMP_NUM_THREADS",
    "OPENBLAS_NUM_THREADS",
    "VECLIB_MAXIMUM_THREADS",
    "MKL_NUM_THREADS",
    "BLIS_NUM_THREADS",
    "NUMEXPR_NUM_THREADS",
)

_SUPPORTED_KINDS = frozenset({
    OperatorKind.LINEAR_SCHUR,
    OperatorKind.MARKOV_ABSORBING,
    OperatorKind.DAG_PATH,
})


@dataclass(frozen=True, slots=True)
class TimingStats:
    median_ms: float
    iqr_ms: float
    p95_ms: float
    p99_ms: float
    ci95_low_ms: float
    ci95_high_ms: float
    batch_iters: int
    raw_ms: list[float]


@dataclass(frozen=True, slots=True)
class BenchmarkRow:
    dataset_id: str
    storage_mode: str
    operator_kind: str
    node_count: int
    capturing_count: int
    nonzeros: int
    repeats: int
    sql: TimingStats
    db_read_lapack: TimingStats
    pure_lapack: TimingStats
    pure_scipy: TimingStats
    sql_vs_db_lapack_ratio: float
    max_abs_err: float
    scipy_max_abs_err: float


def _configure_sqlite_pragmas(conn: sqlite3.Connection) -> None:
    """Enforce deterministic SQLite PRAGMAs before any benchmark query runs."""
    conn.execute("PRAGMA journal_mode = WAL;")
    conn.execute("PRAGMA synchronous = FULL;")
    conn.execute("PRAGMA cache_size = -2000;")
    conn.execute("PRAGMA temp_store = DEFAULT;")
    conn.execute("PRAGMA foreign_keys = ON;")


def _calibrate_iters(fn: Callable[[], Any], min_sample_ms: float) -> int:
    """Choose a fixed batch iteration count once during warmup for >= min_sample_ms."""
    if min_sample_ms <= 0.0:
        return 1
    target_ms = min_sample_ms * 1.15
    t0 = time.perf_counter()
    fn()
    single_ms = (time.perf_counter() - t0) * 1000.0
    if single_ms >= min_sample_ms:
        return 1
    iters = max(2, int(math.ceil(target_ms / max(single_ms, 1e-4))))
    for _ in range(3):
        t1 = time.perf_counter()
        for _ in range(iters):
            fn()
        batch_ms = (time.perf_counter() - t1) * 1000.0
        if batch_ms >= min_sample_ms:
            break
        iters = max(iters + 1, int(math.ceil(iters * (target_ms / max(batch_ms, 1e-4)))))
    return iters


def _run_fixed_batch_ms(fn: Callable[[], Any], iters: int) -> float:
    """Time exactly `iters` consecutive calls and return per-call milliseconds."""
    t0 = time.perf_counter()
    for _ in range(iters):
        fn()
    return ((time.perf_counter() - t0) * 1000.0) / iters


def _compute_stats(samples: list[float], batch_iters: int, seed: int = 42) -> TimingStats:
    arr = np.asarray(samples, dtype=np.float64)
    med = float(np.median(arr))
    iqr = float(np.percentile(arr, 75) - np.percentile(arr, 25))
    p95 = float(np.percentile(arr, 95))
    p99 = float(np.percentile(arr, 99))

    rng = np.random.default_rng(seed)
    boot_idx = rng.integers(0, len(arr), size=(2000, len(arr)))
    boot_medians = np.median(arr[boot_idx], axis=1)
    ci_low, ci_high = np.percentile(boot_medians, [2.5, 97.5])

    return TimingStats(
        median_ms=med,
        iqr_ms=iqr,
        p95_ms=p95,
        p99_ms=p99,
        ci95_low_ms=float(ci_low),
        ci95_high_ms=float(ci_high),
        batch_iters=batch_iters,
        raw_ms=[float(x) for x in samples],
    )


def _checked_max_abs_err(
    actual: np.ndarray,
    ref: np.ndarray,
    tol: float,
    label: str,
) -> float:
    """Compute max |actual - ref|, rejecting NaN/Inf and raising if err > tol."""
    if actual.shape != ref.shape:
        raise RuntimeError(f"{label}: shape mismatch {actual.shape} != {ref.shape}")
    if not np.all(np.isfinite(actual)):
        raise RuntimeError(f"{label}: non-finite values in reduced matrix")
    err = float(np.max(np.abs(actual - ref)))
    if math.isnan(err) or err > tol:
        raise RuntimeError(f"{label}: parity failure max_abs_err={err:.3e} > tol={tol:.1e}")
    return err


def _prepare_lapack_solver(
    full: np.ndarray,
    b_idx: tuple[int, ...],
    i_idx: tuple[int, ...],
    op_kind: OperatorKind,
) -> Callable[[], np.ndarray]:
    """Pre-extract contiguous blocks outside the timed pure-LAPACK loop (symmetric with SciPy)."""
    a = np.ascontiguousarray(full[np.ix_(b_idx, b_idx)], dtype=np.float64)
    if not i_idx:
        return lambda: a.copy()
    b = np.ascontiguousarray(full[np.ix_(b_idx, i_idx)], dtype=np.float64)
    c = np.ascontiguousarray(full[np.ix_(i_idx, b_idx)], dtype=np.float64)
    d = np.ascontiguousarray(full[np.ix_(i_idx, i_idx)], dtype=np.float64)

    if op_kind is OperatorKind.LINEAR_SCHUR:
        return lambda: np.asarray(a - b @ np.linalg.solve(d, c), dtype=np.float64)

    if op_kind in (OperatorKind.MARKOV_ABSORBING, OperatorKind.DAG_PATH):
        eye_minus_d = np.ascontiguousarray(np.eye(len(i_idx), dtype=np.float64) - d)
        return lambda: np.asarray(a + b @ np.linalg.solve(eye_minus_d, c), dtype=np.float64)

    raise ValueError(f"unsupported operator_kind for LAPACK benchmark: {op_kind}")


def _prepare_scipy_solver(
    full: np.ndarray,
    b_idx: tuple[int, ...],
    i_idx: tuple[int, ...],
    op_kind: OperatorKind,
    storage_mode: str,
) -> Callable[[], np.ndarray]:
    """Pre-extract blocks and CSC structures outside the timed pure-SciPy loop."""
    a = np.ascontiguousarray(full[np.ix_(b_idx, b_idx)], dtype=np.float64)
    if not i_idx:
        return lambda: a.copy()
    b = np.ascontiguousarray(full[np.ix_(b_idx, i_idx)], dtype=np.float64)
    c = np.ascontiguousarray(full[np.ix_(i_idx, b_idx)], dtype=np.float64)
    d = np.ascontiguousarray(full[np.ix_(i_idx, i_idx)], dtype=np.float64)

    if op_kind is OperatorKind.LINEAR_SCHUR:
        if storage_mode == "sparse":
            d_csc = scipy.sparse.csc_matrix(d)
            return lambda: np.asarray(
                a - b @ scipy.sparse.linalg.spsolve(d_csc, c), dtype=np.float64
            )
        return lambda: np.asarray(
            a - b @ scipy.linalg.solve(d, c, assume_a="pos"), dtype=np.float64
        )

    if op_kind in (OperatorKind.MARKOV_ABSORBING, OperatorKind.DAG_PATH):
        eye_minus_d = np.eye(len(i_idx), dtype=np.float64) - d
        if storage_mode == "sparse":
            emd_csc = scipy.sparse.csc_matrix(eye_minus_d)
            return lambda: np.asarray(
                a + b @ scipy.sparse.linalg.spsolve(emd_csc, c), dtype=np.float64
            )
        return lambda: np.asarray(a + b @ scipy.linalg.solve(eye_minus_d, c), dtype=np.float64)

    raise ValueError(f"unsupported operator_kind for SciPy benchmark: {op_kind}")


def _discover_dataset_nodes(
    conn: sqlite3.Connection,
    dataset_id: str,
    capturing_states: tuple[int, ...],
) -> tuple[int, ...]:
    """Match SqliteSchurReducer node discovery across system_matrix + capturing_states."""
    rows = conn.execute(
        """
        SELECT row_idx AS node_id FROM system_matrix WHERE dataset_id = ?
        UNION
        SELECT col_idx AS node_id FROM system_matrix WHERE dataset_id = ?
        """,
        (dataset_id, dataset_id),
    ).fetchall()
    discovered = {int(r[0]) for r in rows}
    discovered.update(capturing_states)
    return tuple(sorted(discovered))


def _detect_cpu_brand() -> str:
    if platform.system() == "Darwin":
        try:
            brand = subprocess.check_output(
                ["sysctl", "-n", "machdep.cpu.brand_string"], text=True
            ).strip()
            if brand:
                return brand
        except (OSError, subprocess.SubprocessError):
            pass
    return platform.processor() or platform.machine()


def _detect_blas_backend() -> str:
    try:
        cfg = np.show_config(mode="dicts")
        blas = cfg.get("Build Dependencies", {}).get("blas", {})
        name = blas.get("name", "unknown")
        version = blas.get("version", "")
        return f"{name} {version}".strip()
    except Exception:  # noqa: BLE001
        return "unknown"


def collect_env_metadata(
    conn: sqlite3.Connection,
    *,
    db_path: Path,
    repeats: int,
    warmup: int,
    min_sample_ms: float,
    cold_cache: bool,
    record_runs: bool,
) -> dict[str, Any]:
    """Capture host, library, BLAS, SQLite PRAGMA, and git provenance metadata."""
    git_sha = "unknown"
    git_dirty: bool | None = None
    try:
        git_sha = subprocess.check_output(
            ["git", "rev-parse", "--short", "HEAD"], text=True
        ).strip()
        porcelain = subprocess.check_output(["git", "status", "--porcelain"], text=True).strip()
        git_dirty = bool(porcelain)
    except (OSError, subprocess.SubprocessError):
        pass

    pragmas = {}
    for name in (
        "journal_mode",
        "synchronous",
        "cache_size",
        "temp_store",
        "foreign_keys",
        "wal_autocheckpoint",
    ):
        row = conn.execute(f"PRAGMA {name}").fetchone()
        pragmas[name] = row[0] if row else None

    return {
        "timestamp_utc": datetime.now(timezone.utc).isoformat(),
        "platform": platform.platform(),
        "machine": platform.machine(),
        "cpu_brand": _detect_cpu_brand(),
        "cpu_count": os.cpu_count(),
        "python_version": platform.python_version(),
        "numpy_version": np.__version__,
        "scipy_version": scipy.__version__,
        "blas_backend": _detect_blas_backend(),
        "blas_threads_env": {k: os.environ.get(k, "unset") for k in _BLAS_ENV_KEYS},
        "sqlite_version": sqlite3.sqlite_version,
        "sqlite_pragmas": pragmas,
        "git_sha": git_sha,
        "git_dirty": git_dirty,
        "db_path": str(db_path),
        "repeats": repeats,
        "warmup": warmup,
        "min_sample_ms": min_sample_ms,
        "cold_cache": cold_cache,
        "record_runs": record_runs,
    }


def run_benchmarks(
    db_path: Path,
    repeats: int = 5,
    warmup: int = 2,
    min_sample_ms: float = 200.0,
    cold_cache: bool = False,
    record_runs: bool = True,
    parity_tol: float = 1e-9,
) -> tuple[dict[str, Any], list[BenchmarkRow]]:
    """Benchmark every seeded dataset in db_path without mutating DB mid-loop."""
    if repeats < 1:
        raise ValueError(f"repeats must be >= 1, got {repeats}")
    if warmup < 0:
        raise ValueError(f"warmup must be >= 0, got {warmup}")
    if min_sample_ms < 0.0:
        raise ValueError(f"min_sample_ms must be >= 0, got {min_sample_ms}")

    conn = sqlite3.connect(db_path)
    try:
        _configure_sqlite_pragmas(conn)
        metadata = collect_env_metadata(
            conn,
            db_path=db_path,
            repeats=repeats,
            warmup=warmup,
            min_sample_ms=min_sample_ms,
            cold_cache=cold_cache,
            record_runs=record_runs,
        )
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
            if op_kind not in _SUPPORTED_KINDS:
                raise ValueError(
                    f"dataset {dataset_id!r} has unsupported operator_kind {op_kind_str!r}"
                )

            cap_rows = conn.execute(
                """
                SELECT node_id FROM dataset_capturing_states
                WHERE dataset_id = ?
                ORDER BY position_idx
                """,
                (dataset_id,),
            ).fetchall()
            cap = tuple(int(r[0]) for r in cap_rows)
            all_nodes = _discover_dataset_nodes(conn, dataset_id, cap)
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

            def _run_lapack(
                mat: np.ndarray,
                _op: OperatorKind = op_kind,
                _b: tuple[int, ...] = b_idx,
                _i: tuple[int, ...] = i_idx,
            ) -> np.ndarray:
                if _op is OperatorKind.LINEAR_SCHUR:
                    return reference_linear_schur(mat, _b, _i)
                return reference_absorbing_reduction(mat, _b, _i)

            conn.execute("PRAGMA wal_checkpoint(TRUNCATE);")
            lapack_solver = _prepare_lapack_solver(preloaded, b_idx, i_idx, op_kind)
            scipy_solver = _prepare_scipy_solver(preloaded, b_idx, i_idx, op_kind, storage_mode)
            s_ref = _run_lapack(preloaded)
            _checked_max_abs_err(lapack_solver(), s_ref, parity_tol, f"{dataset_id}/pure_lapack")
            scipy_err = _checked_max_abs_err(
                scipy_solver(), s_ref, parity_tol, f"{dataset_id}/scipy"
            )

            def _run_sql_once(
                _ds: str = dataset_id,
                _cap: tuple[int, ...] = cap,
                _op: OperatorKind = op_kind,
            ) -> Any:
                if cold_cache:
                    fresh = sqlite3.connect(db_path)
                    try:
                        _configure_sqlite_pragmas(fresh)
                        return SqliteSchurReducer(fresh).reduce_to_capturing_states(_ds, _cap, _op)
                    finally:
                        fresh.close()
                return reducer.reduce_to_capturing_states(_ds, _cap, _op)

            def _run_db_lapack_once(
                _ds: str = dataset_id,
                _nodes: tuple[int, ...] = all_nodes,
            ) -> np.ndarray:
                if cold_cache:
                    fresh = sqlite3.connect(db_path)
                    try:
                        _configure_sqlite_pragmas(fresh)
                        mat = SqliteMatrixRepository(fresh).load_matrix(_ds, _nodes)
                        return _run_lapack(mat)
                    finally:
                        fresh.close()
                return _run_lapack(repo.load_matrix(_ds, _nodes))

            # Untimed warmup + strict parity check on SQLite and SciPy.
            passes = 0
            max_err = 0.0
            for _ in range(max(1, warmup)):
                w_res = _run_sql_once()
                passes = w_res.elimination_passes
                err = _checked_max_abs_err(
                    w_res.reduced_matrix, s_ref, parity_tol, f"{dataset_id}/sqlite"
                )
                max_err = max(max_err, err)
                _run_db_lapack_once()
                lapack_solver()
                scipy_solver()

            # Calibrate fixed batch iteration counts ONCE per (dataset, engine).
            sql_iters = 1 if cold_cache else _calibrate_iters(_run_sql_once, min_sample_ms)
            db_lap_iters = (
                1 if cold_cache else _calibrate_iters(_run_db_lapack_once, min_sample_ms)
            )
            pure_lap_iters = _calibrate_iters(lapack_solver, min_sample_ms)
            pure_scipy_iters = _calibrate_iters(scipy_solver, min_sample_ms)

            sql_times: list[float] = []
            db_lapack_times: list[float] = []
            pure_lapack_times: list[float] = []
            pure_scipy_times: list[float] = []

            for _ in range(repeats):
                t0 = time.perf_counter()
                last_sql_res = None
                for _ in range(sql_iters):
                    last_sql_res = _run_sql_once()
                sql_times.append(((time.perf_counter() - t0) * 1000.0) / sql_iters)
                assert last_sql_res is not None
                passes = last_sql_res.elimination_passes
                err = _checked_max_abs_err(
                    last_sql_res.reduced_matrix, s_ref, parity_tol, f"{dataset_id}/sqlite"
                )
                max_err = max(max_err, err)

                db_lapack_times.append(_run_fixed_batch_ms(_run_db_lapack_once, db_lap_iters))
                pure_lapack_times.append(_run_fixed_batch_ms(lapack_solver, pure_lap_iters))
                pure_scipy_times.append(_run_fixed_batch_ms(scipy_solver, pure_scipy_iters))

            sql_stats = _compute_stats(sql_times, sql_iters, seed=42)
            db_lap_stats = _compute_stats(db_lapack_times, db_lap_iters, seed=43)
            pure_lap_stats = _compute_stats(pure_lapack_times, pure_lap_iters, seed=44)
            pure_scipy_stats = _compute_stats(pure_scipy_times, pure_scipy_iters, seed=45)
            ratio = (
                sql_stats.median_ms / db_lap_stats.median_ms
                if db_lap_stats.median_ms > 0
                else float("inf")
            )

            pending_inserts.append(
                (
                    str(uuid.uuid4()),
                    dataset_id,
                    "SqliteSchurReducer",
                    passes,
                    sql_stats.median_ms,
                    max_err,
                )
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
                    sql=sql_stats,
                    db_read_lapack=db_lap_stats,
                    pure_lapack=pure_lap_stats,
                    pure_scipy=pure_scipy_stats,
                    sql_vs_db_lapack_ratio=ratio,
                    max_abs_err=max_err,
                    scipy_max_abs_err=scipy_err,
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
        f"# cpu={metadata['cpu_brand']} ({metadata['cpu_count']} cores) "
        f"py={metadata['python_version']} np={metadata['numpy_version']} "
        f"scipy={metadata['scipy_version']} blas={metadata['blas_backend']} "
        f"sqlite={metadata['sqlite_version']} sha={metadata['git_sha']} "
        f"dirty={metadata['git_dirty']} repeats={metadata['repeats']} "
        f"warmup={metadata['warmup']} min_ms={metadata['min_sample_ms']} "
        f"cold={metadata['cold_cache']} pragmas={metadata['sqlite_pragmas']}"
    )
    header = (
        f"{'dataset_id':<24} {'N':>4} {'M':>3} {'nnz':>6} "
        f"{'SQL med':>9} {'SQL IQR':>8} {'SQL p95':>9} {'DB+LAP':>8} "
        f"{'LAP':>7} {'SciPy':>7} {'Ratio':>7} {'max_err':>10}"
    )
    print(header)
    print("-" * len(header))
    for r in rows:
        print(
            f"{r.dataset_id:<24} {r.node_count:>4} {r.capturing_count:>3} {r.nonzeros:>6} "
            f"{r.sql.median_ms:>9.2f} {r.sql.iqr_ms:>8.2f} {r.sql.p95_ms:>9.2f} "
            f"{r.db_read_lapack.median_ms:>8.3f} {r.pure_lapack.median_ms:>7.3f} "
            f"{r.pure_scipy.median_ms:>7.3f} {r.sql_vs_db_lapack_ratio:>6.1f}x "
            f"{r.max_abs_err:>10.2e}"
        )


def main() -> None:
    parser = argparse.ArgumentParser(description="Honest SQL vs. LAPACK/SciPy benchmark runner.")
    parser.add_argument("db_path", nargs="?", default="data/dgs.db", type=Path)
    parser.add_argument("--repeats", type=int, default=5)
    parser.add_argument("--warmup", type=int, default=2)
    parser.add_argument("--min-sample-ms", type=float, default=200.0)
    parser.add_argument("--cold-cache", action="store_true")
    parser.add_argument("--no-record", action="store_true")
    parser.add_argument("--json", action="store_true", dest="as_json")
    parser.add_argument("--output", type=Path, default=None)
    args = parser.parse_args()

    metadata, bench_rows = run_benchmarks(
        args.db_path,
        repeats=args.repeats,
        warmup=args.warmup,
        min_sample_ms=args.min_sample_ms,
        cold_cache=args.cold_cache,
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

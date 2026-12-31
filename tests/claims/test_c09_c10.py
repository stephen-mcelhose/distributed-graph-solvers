"""Falsifiable claim tests for C-09 (benchmark integrity & scaling) and C-10 (float32 drift)."""

from __future__ import annotations

import importlib.util
import sqlite3
import time
from pathlib import Path
from typing import Any

import numpy as np

from dgs.db.loader import SqliteMatrixRepository
from dgs.fixtures.generators import generate_dense_spd_dataset
from dgs.solvers.operators import reference_linear_schur
from dgs.solvers.sql_schur import SqliteSchurReducer
from dgs.types import OperatorKind

_BENCH_PATH = (
    Path(__file__).resolve().parents[2] / "sketches" / "python" / "schur_microbenchmark.py"
)


def _load_v5_benchmark_class() -> type[Any]:
    spec = importlib.util.spec_from_file_location("schur_microbenchmark", _BENCH_PATH)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.SchurMicroBenchmark


def test_c09_v5_microbatch_sweep_is_synthetic_formula() -> None:
    """C-09a: Frozen schur_microbenchmark adds hardcoded w * 0.05 ms instead of real I/O."""
    bm_cls = _load_v5_benchmark_class()
    bm = bm_cls()
    results = bm.benchmark_microbatch_window_sweep()

    for row in results:
        diff = row["total_pipeline_latency_ms"] - row["solver_latency_ms"]
        expected_synthetic = row["window_ms"] * 0.05
        assert abs(diff - expected_synthetic) <= 0.02


def test_c09_sqlite_lags_lapack_at_n60_and_dgs_leaks_zero_tables(
    migrated_db: sqlite3.Connection,
) -> None:
    """C-09b: Even clean-room SQLite lags DB-read+LAPACK by >5x at N=60, while leaking 0 tables."""
    repo = SqliteMatrixRepository(migrated_db)
    reducer = SqliteSchurReducer(migrated_db)
    cap = tuple(range(1, 13))  # Appendix A: M = 12 Capturing States
    spec = generate_dense_spd_dataset("bench-n60", num_nodes=60, capturing_states=cap, seed=42)
    repo.save_dataset(spec)

    tables_before = {
        r[0]
        for r in migrated_db.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table'"
        ).fetchall()
    }

    t0 = time.perf_counter()
    sql_res = reducer.reduce_to_capturing_states("bench-n60", cap, OperatorKind.LINEAR_SCHUR)
    sql_ms = (time.perf_counter() - t0) * 1000.0

    # Apples-to-apples: include reading matrix from SQLite + LAPACK solve
    t1 = time.perf_counter()
    full_mat = repo.load_matrix("bench-n60", spec.all_nodes)
    b_idx = tuple(range(12))
    i_idx = tuple(range(12, 60))
    lapack_s = reference_linear_schur(full_mat, b_idx, i_idx)
    lapack_with_read_ms = (time.perf_counter() - t1) * 1000.0

    tables_after = {
        r[0]
        for r in migrated_db.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table'"
        ).fetchall()
    }
    assert tables_after == tables_before
    np.testing.assert_allclose(sql_res.reduced_matrix, lapack_s, atol=1e-10)
    assert sql_ms > lapack_with_read_ms * 5.0


def test_c10_float32_real_degrades_precision_past_verification_claim() -> None:
    """C-10: Executing N=15, M=5 2x2 Schur elimination in float32 (PG REAL) exceeds 1e-6 error."""
    rng = np.random.default_rng(43)
    raw = rng.standard_normal((15, 15))
    mat64 = raw.T @ raw + np.eye(15, dtype=np.float64) * 2.5

    b_idx = tuple(range(5))
    i_idx = tuple(range(5, 15))
    s_true64 = reference_linear_schur(mat64, b_idx, i_idx)

    # Simulate PostgreSQL REAL (IEEE 754 float32) sequential 2x2 Schur elimination
    curr = mat64.astype(np.float32)
    while curr.shape[0] > 5:
        k = curr.shape[0]
        a = curr[: k - 2, : k - 2]
        b = curr[: k - 2, k - 2 :]
        c = curr[k - 2 :, : k - 2]
        d = curr[k - 2 :, k - 2 :]
        det = np.float32(d[0, 0] * d[1, 1] - d[0, 1] * d[1, 0])
        inv_d = np.array([[d[1, 1], -d[0, 1]], [-d[1, 0], d[0, 0]]], dtype=np.float32) / det
        curr = (a - (b @ inv_d) @ c).astype(np.float32)

    max_err_f32 = float(np.max(np.abs(curr.astype(np.float64) - s_true64)))
    assert max_err_f32 > 1e-6  # violates 1e-15 / 1e-11 Verification Matrix claim

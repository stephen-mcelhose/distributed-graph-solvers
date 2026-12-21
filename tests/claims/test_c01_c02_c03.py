"""Falsifiable claim tests C-01, C-02, C-03, and C-05 against frozen v5 prototype.

Directly imports sketches/python/sqlite_schur_test-v5.py (untouched baseline) to
empirically prove each failure mode before verifying our clean-room Layer 3 fix.
"""

from __future__ import annotations

import importlib.util
from pathlib import Path
from typing import Any

import numpy as np

from dgs.solvers.operators import reference_linear_schur

_V5_PATH = Path(__file__).resolve().parents[2] / "sketches" / "python" / "sqlite_schur_test-v5.py"


def _load_v5_solver_class() -> type[Any]:
    spec = importlib.util.spec_from_file_location("sqlite_schur_test_v5", _V5_PATH)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.GenericSqliteSchurSolverV5


def test_c01_and_c02_v5_sql_fails_on_sparse_matrix_fill_in_and_null_pivots() -> None:
    """C-01 & C-02: Sparse-loaded table causes v5 LEFT JOIN to drop fill-in and NULL-poison det."""
    solver_cls = _load_v5_solver_class()
    solver = solver_cls()

    # Load ONLY non-zero entries of a 4x4 SPD matrix:
    # A = diag(4, 4) (no (1,2) row), B[1,3]=1, C[3,2]=1, D = diag(2, 2) (no (3,4)/(4,3) rows)
    solver.cursor.execute(
        "CREATE TABLE sparse_m (row_idx INT, col_idx INT, cell_value REAL, "
        "PRIMARY KEY (row_idx, col_idx))"
    )
    sparse_rows = [
        (1, 1, 4.0),
        (2, 2, 4.0),
        (1, 3, 1.0),
        (3, 2, 1.0),
        (3, 3, 2.0),
        (4, 4, 2.0),
    ]
    solver.cursor.executemany("INSERT INTO sparse_m VALUES (?, ?, ?)", sparse_rows)
    solver.conn.commit()

    # C-02: check_pivot_conditioning crashes with TypeError because absent (3,4)/(4,3) yield None
    try:
        solver.check_pivot_conditioning("sparse_m", 3, 4)
        raised_type_error = False
    except TypeError:
        raised_type_error = True
    assert raised_type_error is True

    # Even if we supply zero pivot off-diagonals so check_pivot_conditioning passes,
    # C-01: v5's LEFT JOIN drops the newly induced fill-in entry (1, 2) = -0.5!
    solver.cursor.executemany("INSERT INTO sparse_m VALUES (?, ?, ?)", [(3, 4, 0.0), (4, 3, 0.0)])
    solver.conn.commit()

    s_sql, _ = solver.cascade_solve("sparse_m", all_nodes=[1, 2, 3, 4], capturing_states=[1, 2])
    assert s_sql[0, 1] == 0.0  # true S[0, 1] is -0.5; LEFT JOIN silently dropped it


def test_c03_v5_leaves_one_internal_node_uneliminated_when_count_is_odd() -> None:
    """C-03: N=8, M=5 (3 internal nodes) causes v5 to return a 6x6 matrix instead of 5x5."""
    solver_cls = _load_v5_solver_class()
    solver = solver_cls()

    rng = np.random.default_rng(7)
    r = rng.standard_normal((8, 8))
    mat = r.T @ r + np.eye(8) * 2.5

    solver.load_matrix("m8", mat)
    s_sql, final_nodes = solver.cascade_solve(
        "m8", all_nodes=list(range(1, 9)), capturing_states=[1, 2, 3, 4, 5]
    )
    assert s_sql.shape == (6, 6)
    assert len(final_nodes) == 6


def test_c05_v5_unsorted_capturing_states_causes_permutation_mismatch() -> None:
    """C-05: Passing capturing_states=[5, 1, 3] causes v5 output to be ordered [1, 3, 5]."""
    solver_cls = _load_v5_solver_class()
    solver = solver_cls()

    rng = np.random.default_rng(13)
    mat = rng.standard_normal((7, 7)) + np.eye(7) * 5.0
    cap_states = [5, 1, 3]
    all_nodes = list(range(1, 8))

    solver.load_matrix("m7", mat)
    s_sql, final_nodes = solver.cascade_solve(
        "m7", all_nodes=all_nodes, capturing_states=cap_states
    )

    boundary_idx = tuple(n - 1 for n in cap_states)
    internal_idx = tuple(n - 1 for n in all_nodes if n not in cap_states)
    s_true = reference_linear_schur(mat, boundary_idx, internal_idx)

    assert final_nodes == [1, 3, 5]  # ignored caller order [5, 1, 3]
    assert float(np.max(np.abs(s_sql - s_true))) > 1e-1

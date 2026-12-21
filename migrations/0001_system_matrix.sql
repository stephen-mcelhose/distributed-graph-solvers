-- 0001_system_matrix.sql
-- Core schema for repeatable graph/matrix state-reduction storage and runs.

CREATE TABLE IF NOT EXISTS matrix_datasets (
    dataset_id TEXT PRIMARY KEY,
    description TEXT NOT NULL,
    node_count INTEGER NOT NULL,
    storage_mode TEXT NOT NULL CHECK (storage_mode IN ('sparse', 'dense')),
    operator_kind TEXT NOT NULL CHECK (
        operator_kind IN ('linear_schur', 'markov_absorbing', 'dag_path', 'tropical_min_plus')
    ),
    seed INTEGER,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS dataset_capturing_states (
    dataset_id TEXT NOT NULL REFERENCES matrix_datasets(dataset_id) ON DELETE CASCADE,
    position_idx INTEGER NOT NULL,
    node_id INTEGER NOT NULL,
    PRIMARY KEY (dataset_id, position_idx),
    UNIQUE (dataset_id, node_id)
);

CREATE TABLE IF NOT EXISTS system_matrix (
    dataset_id TEXT NOT NULL REFERENCES matrix_datasets(dataset_id) ON DELETE CASCADE,
    row_idx INTEGER NOT NULL,
    col_idx INTEGER NOT NULL,
    cell_value DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (dataset_id, row_idx, col_idx)
);

CREATE INDEX IF NOT EXISTS idx_system_matrix_col
    ON system_matrix (dataset_id, col_idx, row_idx);

CREATE TABLE IF NOT EXISTS reduction_runs (
    run_id TEXT PRIMARY KEY,
    dataset_id TEXT NOT NULL REFERENCES matrix_datasets(dataset_id) ON DELETE CASCADE,
    solver_name TEXT NOT NULL,
    elimination_passes INTEGER NOT NULL,
    elapsed_ms DOUBLE PRECISION NOT NULL,
    max_abs_error DOUBLE PRECISION,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- 0004_expand_semiring_operator_kinds.sql
-- Expand SQL operator_kind / semiring_type CHECK constraints to support
-- relational SQLite 2x2 Kleene-star elimination across all 6 scalar semirings.
-- Follows SQLite's documented table-rebuild pattern:
-- https://www.sqlite.org/lang_altertable.html#otheralter

PRAGMA foreign_keys = OFF;

DROP TABLE IF EXISTS matrix_datasets_new;
CREATE TABLE matrix_datasets_new (
    dataset_id TEXT PRIMARY KEY,
    description TEXT NOT NULL,
    node_count INTEGER NOT NULL,
    storage_mode TEXT NOT NULL CHECK (storage_mode IN ('sparse', 'dense')),
    operator_kind TEXT NOT NULL CHECK (
        operator_kind IN (
            'equilibrium_linear_schur',
            'markov_absorbing',
            'dag_path',
            'tropical_min_plus',
            'tropical_max_plus',
            'bottleneck',
            'sum_product',
            'max_product',
            'boolean'
        )
    ),
    seed INTEGER,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO matrix_datasets_new (
    dataset_id, description, node_count, storage_mode, operator_kind, seed, created_at
)
SELECT
    dataset_id, description, node_count, storage_mode, operator_kind, seed, created_at
FROM matrix_datasets;

DROP TABLE matrix_datasets;
ALTER TABLE matrix_datasets_new RENAME TO matrix_datasets;

DROP TABLE IF EXISTS detector_decoders_new;
CREATE TABLE detector_decoders_new (
    detector_id TEXT PRIMARY KEY,
    semiring_type TEXT NOT NULL CHECK (
        semiring_type IN (
            'equilibrium_linear_schur',
            'markov_absorbing',
            'dag_path',
            'tropical_min_plus',
            'tropical_max_plus',
            'bottleneck',
            'sum_product',
            'max_product',
            'probability',
            'boolean'
        )
    ),
    dataset_id TEXT REFERENCES matrix_datasets(dataset_id) ON DELETE SET NULL
);

INSERT INTO detector_decoders_new (detector_id, semiring_type, dataset_id)
SELECT detector_id, semiring_type, dataset_id
FROM detector_decoders;

DROP TABLE detector_decoders;
ALTER TABLE detector_decoders_new RENAME TO detector_decoders;

PRAGMA foreign_keys = ON;

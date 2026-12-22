-- 0003_align_operator_family_names.sql
-- Align SQL operator_kind / semiring_type CHECK constraints with canonical
-- go/graph/types.go OperatorFamily strings:
--   'equilibrium_linear_schur', 'markov_absorbing', 'acyclic_dag_path'.

PRAGMA foreign_keys = OFF;

CREATE TABLE matrix_datasets_new (
    dataset_id TEXT PRIMARY KEY,
    description TEXT NOT NULL,
    node_count INTEGER NOT NULL,
    storage_mode TEXT NOT NULL CHECK (storage_mode IN ('sparse', 'dense')),
    operator_kind TEXT NOT NULL CHECK (
        operator_kind IN (
            'equilibrium_linear_schur',
            'markov_absorbing',
            'acyclic_dag_path',
            'tropical_min_plus'
        )
    ),
    seed INTEGER,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO matrix_datasets_new (
    dataset_id, description, node_count, storage_mode, operator_kind, seed, created_at
)
SELECT
    dataset_id,
    description,
    node_count,
    storage_mode,
    CASE operator_kind
        WHEN 'linear_schur' THEN 'equilibrium_linear_schur'
        WHEN 'dag_path' THEN 'acyclic_dag_path'
        ELSE operator_kind
    END,
    seed,
    created_at
FROM matrix_datasets;

DROP TABLE matrix_datasets;
ALTER TABLE matrix_datasets_new RENAME TO matrix_datasets;

CREATE TABLE detector_decoders_new (
    detector_id TEXT PRIMARY KEY,
    semiring_type TEXT NOT NULL CHECK (
        semiring_type IN (
            'equilibrium_linear_schur',
            'markov_absorbing',
            'acyclic_dag_path',
            'tropical_min_plus',
            'probability',
            'boolean'
        )
    ),
    dataset_id TEXT REFERENCES matrix_datasets(dataset_id) ON DELETE SET NULL
);

INSERT INTO detector_decoders_new (detector_id, semiring_type, dataset_id)
SELECT
    detector_id,
    CASE semiring_type
        WHEN 'linear_schur' THEN 'equilibrium_linear_schur'
        WHEN 'dag_path' THEN 'acyclic_dag_path'
        ELSE semiring_type
    END,
    dataset_id
FROM detector_decoders;

DROP TABLE detector_decoders;
ALTER TABLE detector_decoders_new RENAME TO detector_decoders;

PRAGMA foreign_keys = ON;

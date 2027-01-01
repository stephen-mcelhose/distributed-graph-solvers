# `sqliteadapter`

Internal SQLite persistence and benchmark adapter for reading seeded system graphs and recording reduction runs against [`migrations/0001_system_matrix.sql`](../../../migrations/0001_system_matrix.sql). Uses the pure-Go [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) driver (zero CGO).

## Domain Prose Read-Aloud

- **Connect / Wrap ([`Open`](repository.go#L44), [`NewRepository`](repository.go#L62), [`Close`](repository.go#L73)):** Reject empty paths or nil `*sql.DB` handles; [`Open`](repository.go#L44) delegates connection (with `foreign_keys(1)` and `busy_timeout(5000)` via [`buildSQLiteDSN`](leaves.go#L22)) and ping verification to [`openSQLiteConnection`](leaves.go#L33) and owns closing the handle, while [`NewRepository`](repository.go#L62) wraps caller-owned connections.
- **List Seeded Datasets ([`Repository.ListDatasets`](repository.go#L82)):** Query [`DatasetSummary`](repository.go#L16) rows ([`queryDatasetSummaries`](leaves.go#L48)) ordered by storage mode, operator kind, node count, and dataset ID, translating SQL `storage_mode` ([`translateStorageMode`](leaves.go#L153)) and `operator_kind` ([`translateOperatorKind`](leaves.go#L145)) at the adapter boundary.
- **Load System Graph ([`Repository.LoadSystemGraph`](repository.go#L88)):** Reject empty dataset IDs, read the [`datasetHeader`](leaves.go#L14) ([`readDatasetHeader`](leaves.go#L117)), translate `operator_kind` into a declared [`OperatorFamily`](https://github.com/stephen-mcelhose/star-schur/blob/v0.1.0/graph/types.go#L13) ([`translateOperatorKind`](leaves.go#L145)), load caller-ordered [`CapturingStates`](https://github.com/stephen-mcelhose/star-schur/blob/v0.1.0/graph/types.go#L98) ([`readOrderedCapturingStates`](leaves.go#L164)), read finite [`Edge`](https://github.com/stephen-mcelhose/star-schur/blob/v0.1.0/graph/types.go#L90) weights ([`readSystemMatrixEdges`](leaves.go#L201)), and assemble an immutable [`SystemGraph`](https://github.com/stephen-mcelhose/star-schur/blob/v0.1.0/graph/types.go#L101).
- **Record Reduction Run ([`Repository.RecordReductionRun`](repository.go#L125)):** Validate [`ReductionRunRecord`](repository.go#L27) invariants ([`validateReductionRunRecord`](leaves.go#L253)) and insert into `reduction_runs` ([`insertReductionRun`](leaves.go#L275)).

## Running Benchmarks

```bash
make db-reset && make seed
make go-bench
```

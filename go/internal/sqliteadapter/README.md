# `sqliteadapter`

Internal SQLite persistence and benchmark adapter for reading seeded system graphs and recording reduction runs against [`migrations/0001_system_matrix.sql`](../../../migrations/0001_system_matrix.sql). Uses the pure-Go [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) driver (zero CGO).

## Domain Prose Read-Aloud

- **Connect / Wrap ([`Open`](repository.go#L45), [`NewRepository`](repository.go#L63), [`Close`](repository.go#L74)):** Reject empty paths or nil `*sql.DB` handles; [`Open`](repository.go#L45) delegates connection (with `foreign_keys(1)` and `busy_timeout(5000)` via [`buildSQLiteDSN`](leaves.go#L23)) and ping verification to [`openSQLiteConnection`](leaves.go#L34) and owns closing the handle, while [`NewRepository`](repository.go#L63) wraps caller-owned connections.
- **List Seeded Datasets ([`Repository.ListDatasets`](repository.go#L83)):** Query [`DatasetSummary`](repository.go#L17) rows ([`queryDatasetSummaries`](leaves.go#L49)) ordered by storage mode, operator kind, node count, and dataset ID, translating SQL `storage_mode` ([`translateStorageMode`](leaves.go#L171)) and `operator_kind` ([`translateOperatorKind`](leaves.go#L154)) at the adapter boundary.
- **Load System Graph ([`Repository.LoadSystemGraph`](repository.go#L89)):** Reject empty dataset IDs, read the [`datasetHeader`](leaves.go#L15) ([`readDatasetHeader`](leaves.go#L118)), translate `operator_kind` into a declared [`OperatorFamily`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/graph/types.go#L13) ([`translateOperatorKind`](leaves.go#L154)), load caller-ordered [`CapturingStates`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/graph/types.go#L98) ([`readOrderedCapturingStates`](leaves.go#L182)), read finite [`Edge`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/graph/types.go#L90) weights ([`readSystemMatrixEdges`](leaves.go#L219)), and assemble an immutable [`SystemGraph`](https://github.com/stephen-mcelhose/star-schur/blob/v0.3.1/graph/types.go#L101).
- **Record Reduction Run ([`Repository.RecordReductionRun`](repository.go#L126)):** Validate [`ReductionRunRecord`](repository.go#L28) invariants ([`validateReductionRunRecord`](leaves.go#L271)) and insert into `reduction_runs` ([`insertReductionRun`](leaves.go#L293)).

## Running Benchmarks

```bash
make db-reset && make seed
make go-bench
```

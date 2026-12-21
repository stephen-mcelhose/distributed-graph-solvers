# `sqliteadapter`

Internal SQLite persistence and benchmark adapter for reading seeded system graphs and recording reduction runs against [`migrations/0001_system_matrix.sql`](../../../migrations/0001_system_matrix.sql). Uses the pure-Go [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) driver (zero CGO).

## Domain Prose Read-Aloud

- **Connect / Wrap ([`Open`](repository.go#L44), [`NewRepository`](repository.go#L62), [`Close`](repository.go#L73)):** Reject empty paths or nil `*sql.DB` handles; [`Open`](repository.go#L44) delegates connection and ping verification to [`openSQLiteConnection`](leaves.go#L21) and owns closing the handle, while [`NewRepository`](repository.go#L62) wraps caller-owned connections.
- **List Seeded Datasets ([`Repository.ListDatasets`](repository.go#L82)):** Query [`DatasetSummary`](repository.go#L16) rows ([`queryDatasetSummaries`](leaves.go#L33)) ordered by storage mode, operator kind, node count, and dataset ID, translating SQL `storage_mode` ([`translateStorageMode`](leaves.go#L145)) and `operator_kind` ([`translateOperatorKind`](leaves.go#L130)) at the adapter boundary.
- **Load System Graph ([`Repository.LoadSystemGraph`](repository.go#L88)):** Reject empty dataset IDs, read the [`datasetHeader`](leaves.go#L13) ([`readDatasetHeader`](leaves.go#L102)), translate `operator_kind` into a declared [`OperatorFamily`](../graph/types.go#L15) ([`translateOperatorKind`](leaves.go#L130)), load caller-ordered [`CapturingStates`](../graph/types.go#L51) ([`readOrderedCapturingStates`](leaves.go#L156)), read finite [`Edge`](../graph/types.go#L43) weights ([`readSystemMatrixEdges`](leaves.go#L193)), and assemble an immutable [`SystemGraph`](../graph/types.go#L54).
- **Record Reduction Run ([`Repository.RecordReductionRun`](repository.go#L125)):** Validate [`ReductionRunRecord`](repository.go#L27) invariants ([`validateReductionRunRecord`](leaves.go#L241)) and insert into `reduction_runs` ([`insertReductionRun`](leaves.go#L266)).

## Running Benchmarks

```bash
make db-reset && make seed
make go-bench
```

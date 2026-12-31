# Verified Mathematical Definitions Ledger

Track authoritative web-verified mathematical definitions for each specable
surface. Annotate each entry with the `git` SHA of the last full comparison so
the `runnable-spec` validator only requires a full re-comparison when the
underlying implementation file(s) change after that SHA.

| Surface | Implementation File(s) | Authoritative Math Reference | Verified SHA | Notes |
| --- | --- | --- | --- | --- |
| `Semiring` | `go/semiring/semiring.go`, `go/semiring/*.go` | https://en.wikipedia.org/wiki/Semiring (star-semiring: `a* = 1 ⊕ a a* = 1 ⊕ a* a`) | `4c1415d` | **PASS:** Fixed `Log.Plus(+Inf,+Inf)`, `semiring_prop_test.go` typo/classification, and metadata-first `go/semiring/README.md`. |
| `Star2x2` | `go/semiring/schur.go` | https://en.wikipedia.org/wiki/Kleene_algebra (block star: `F = A + B D* C`, `s11 = D* + D* C F* B D*`) | `4c1415d` | **PASS:** Verified both left and right Kleene fixed points; removed duplicate `TropicalMinPlus.Star2x2`. |
| `MatrixElimination` | `go/semiring/schur.go`, `go/reducer/working_matrix.go` | https://en.wikipedia.org/wiki/Schur_complement (`S = A ⊕ B D* C`) | `4c1415d` | **PASS:** Exact non-commutative `B ⊗ D* ⊗ C` order in `working_matrix.go` kernels. |
| `WorkingMatrix` | `go/reducer/working_matrix.go` | https://en.wikipedia.org/wiki/Schur_complement (in-place tail elimination) | `4c1415d` | **PASS:** `newWorkingMatrix`, `Get`/`Set`/`Accumulate`, `Reset` (non-empty + 0-node), and independent `projectOntoCapturingStates` verified. |
| `ReduceSemiringAcrossSubdomains` | `go/reducer/semiring_scatter.go` | https://en.wikipedia.org/wiki/Schur_complement (disjoint subdomain additivity `S = A ⊕ V_1 ⊕ ... ⊕ V_K`) | `4c1415d` | **PASS:** `partitionSemiringGraph` skips `zero`, `ctx` checked at entry, typed `*SemiringBackdoorEdgesError[T]`, `gocognit ≤ 12`, `gocyclo ≤ 9`. |
| `BuildWeightedLaplacian` | `go/graph/laplacian.go` | https://en.wikipedia.org/wiki/Laplacian_matrix (weighted Laplacian `L = D - W`, symmetric, zero row sums, PSD quadratic form) | `9b13d59` | **PASS:** Rejects self-loops and non-positive/non-finite weights; verifies symmetry, zero row sums, `L_ii = sum w_ij`, and PSD quadratic form via `rapid`. |
| `routing` | `go/domain/routing/routing.go` | Kurose & Ross *Computer Networking* Ch. 5; Mohri (2002) semiring shortest-distance | `ce1350b` | **PASS:** `TropicalMinPlus`, `Bottleneck`, `Lexicographic` parity vs Floyd–Warshall/max-min + zoned parity + Kurose & Ross example. |
| `kron` | `go/domain/kron/kron.go` | Dörfler & Bullo (2013) *Kron Reduction of Graphs with Applications to Electrical Networks* | `ce1350b` | **PASS:** Delegates to `graph.BuildWeightedLaplacian` + `StateReducer`; verifies symmetry, zero row sums, parallel lines, isolated buses, floating islands, zoned parity, and `NaN` policy rejection. |
| `netkat` | `go/domain/netkat/netkat.go` | Anderson et al. (POPL 2014) *NetKAT: Semantic Foundations for Networks* | `ce1350b` | **PASS:** `Boolean` BFS parity, `Regexp` self-loop `a(b)*c`, sentinel rejection, and cross-zone backdoor rejection. |
| `factor` | `go/domain/factor/factor.go` | Koller & Friedman *Probabilistic Graphical Models* Ch. 9; https://en.wikipedia.org/wiki/Neumann_series (`ρ(D) < 1`) | `ce1350b` | **PASS:** Brute-force marginalization parity, convergent self-loop closure, `SumProductGuard` divergence rejection, and cross-zone backdoor rejection. |
| `viterbi` | `go/domain/viterbi/viterbi.go` | Rabiner (1989) *A Tutorial on Hidden Markov Models*; https://en.wikipedia.org/wiki/Log_semiring (positive log-prob convention) | `ce1350b` | **PASS:** Unrolled trellis MAP & log-marginal `rapid` parity, `LogGuard` divergence rejection, `StepMAP` belief/table validation, and Rabiner Weather HMM example. |
| `OperatorFamily` / `StorageMode` / `BoundaryOperator` | `go/graph/types.go` | https://en.wikipedia.org/wiki/Schur_complement (boundary operator lookup and operator family contracts) | `5cc3012` | **PASS:** Fixed `argmax`→`argmin`, PSD vs SPD wording, and added `OperatorFamilyTropicalMinPlus` to `doc.go`. |
| `Compose` / `Hierarchical` | `go/reducer/compose.go`, `go/reducer/hierarchical_test.go` | George (1973) Nested Dissection (DOI `10.1137/0710032`); Crabtree & Haynsworth (1969) Schur quotient identity; Lehmann (1977); Mohri (2002) | `5cc3012` | **PASS:** Added duplicate `CapturingStates` rejection, `maps.Clone(subdomains)`, conflicting non-top subdomain check, and real `rapid` draws for top-node exclusion. |

## Phase 7 & Phase 8A Verified Primary Links (SQLite Semirings & OTLP Telemetry)

| Surface / Construct | Verified Primary Source |
| :--- | :--- |
| SQLite Aggregate Functions (`MIN`, `MAX`, `SUM` for $\oplus$) | https://www.sqlite.org/lang_aggfunc.html |
| SQLite Multi-Argument Scalar `min(X, Y, ...)` (`Bottleneck` $\otimes$) | https://www.sqlite.org/lang_corefunc.html#min_multi |
| SQLite `WITH` Common Table Expressions (`d_star_tbl`, `combined`) | https://www.sqlite.org/lang_with.html |
| SQLite `CREATE TEMP TABLE` (connection-isolated working tables) | https://www.sqlite.org/lang_createtable.html |
| SQLite Table-Rebuild Migration Pattern (`0004_expand_semiring_operator_kinds.sql`) | https://www.sqlite.org/lang_altertable.html#otheralter |
| Relational Semiring `JOIN` ($\otimes$) / `GROUP BY` ($\oplus$) (Green et al., PODS 2007) | https://web.cs.ucdavis.edu/~green/papers/pods07.pdf |
| OpenTelemetry OTLP Trace JSON Schema (`examples/trace.json`) | https://github.com/open-telemetry/opentelemetry-proto/blob/main/examples/trace.json |
| OpenTelemetry GenAI Client Inference Conventions (`gen_ai.usage.*`) | https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md |
| LangChain / LangSmith OpenTelemetry Tracing (`LANGSMITH_OTEL_ENABLED`) | https://docs.langchain.com/langsmith/trace-with-opentelemetry |
| `ExpectedInteriorSojourn` (`T-10`) | https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps |
| `OTelSpanAdapter` / `computeClampedSelfTimeMS` (`T-11`, `self_time`) | https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/connector/spanmetricsconnector/README.md |

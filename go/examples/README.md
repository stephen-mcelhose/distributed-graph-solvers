# Worked Seam Examples (`go/examples/`)

How raw operational data turns into discrete states, edge weights, and `CapturingStates` is **always domain-specific**. Rather than building a generic telemetry-to-graph framework, `go/graph`, `go/measurement`, and `go/reducer` stay pure math, and this directory teaches the seam through runnable, CI-verified examples.

## Good-Example Rubric
Every example in `go/examples/` satisfies all 6 criteria:
1. **Real upstream input shape:** Starts from authentic production records (DB/Cypher exports, trace JSONL, CI workflow job JSON) with a thin adapter crossing the seam — never pre-built `[]graph.Edge`.
2. **Explicit $X$ vs. $Y$ rationale:** States *why* each node belongs in Capturing States ($X$) vs. eliminated internal nodes ($Y$).
3. **`OperatorFamily` & losslessness boundary:** Links [`docs/paper.md` §6.1](../../docs/paper.md#61-choosing-the-right-operator-family--sojourn-model) and states what is preserved vs. intentionally discarded.
4. **Non-trivial reduction:** Includes competing multi-hop paths, retry loops, or leaky timeouts where raw direct edges give the wrong answer.
5. **Actionable interpretation:** Shows the concrete decision made from `BoundaryOperator.At(src, dst)`.
6. **CI-verified & zero library leakage:** Runs as an `Example*` test under `go test -race ./...` importing only public `go/graph`, `go/measurement`, and `go/reducer`.

## Examples

| File | Upstream Domain & Format | Operator Family | What It Demonstrates |
| :--- | :--- | :--- | :--- |
| [`graphdb_example_test.go`](graphdb_example_test.go) | [RelateDB](https://relatedb.ai/cookbook) Cypher export (`DEPENDS_ON` / `AFFECTED_BY`, acyclic lockfile/SCC graph) | `dag_path` + `tropical_min_plus` *(Experimental)* | Keeps direct dependencies (`express`, `legacy-proxy`) in $X$ alongside `GHSA-37ch-88jc-xwx2` (with `AFFECTED_BY` = 0 hops) to identify every actionable upgrade lever and true dependency depth. |
| [`agent_telemetry_example_test.go`](agent_telemetry_example_test.go) | Nested LangSmith / LangGraph JSONL (`id`, `trace_id`, `parent_run_id`, `langgraph_step`, `start_time`, `end_time`, `error`) | `markov_absorbing` | Filters out root + nested `ChatOpenAI` sub-spans, routes stale timeouts to `_timed_out_sink`, collapses retry/reflect loops onto `{plan, final_answer, failed}`, and applies `ConditionOnBoundarySurvival`. |
| [`gated_process_example_test.go`](gated_process_example_test.go) | Joined CI/CD workflow-DAG + run-telemetry JSON (`needs`, `artifact_produced`, `is_gate`, timestamps) | `dag_path` + `tropical_min_plus` *(Experimental, negated for max-plus)* | Collapses intermediate verification jobs onto mandatory release gates (`spec_signed` → `build_verified` → `released`), computing required parallel check chains and exact AND-join **critical-path duration** (`22 min`). |
| [`hypothesis_refinement_example_test.go`](hypothesis_refinement_example_test.go) | [Arbor](https://ruc-nlpir.github.io/Arbor/) hypothesis-tree trajectory JSONL (BrowseComp case study with revise/backprop loops) | `markov_absorbing` + `ReduceAcrossSubdomains` | Eliminates parallel research branches (`branch_rebuttal`, `branch_judge`) concurrently to compute exact per-branch yield `P(MERGED | branch_k)` for compute-budget allocation. |

Run all examples directly:
```bash
cd go && go test -v -race ./examples
```

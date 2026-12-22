package examples_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// langSmithRunRecord mirrors the real LangSmith / LangGraph run trace JSON schema
// (id, trace_id, parent_run_id, name, run_type, start_time, end_time, error).
type langSmithRunRecord struct {
	ID          string     `json:"id"`
	TraceID     string     `json:"trace_id"`
	ParentRunID *string    `json:"parent_run_id"`
	Name        string     `json:"name"`
	RunType     string     `json:"run_type"`
	StartTime   time.Time  `json:"start_time"`
	EndTime     *time.Time `json:"end_time"`
	Error       *string    `json:"error"`
}

// Example_langGraphTraceMarkovReduction demonstrates the seam from raw LangSmith /
// LangGraph JSONL trace exports into measurement.TransitionEvent ->
// measurement.BuildMarkovTransitionGraph -> StateReducer.ReduceToCapturingStates.
//
// Why X vs Y:
//   - Capturing States X = {plan, final_answer, failed}: coarse lifecycle milestones
//     used for SLA alerting and routing decisions.
//   - Internal States Y = {tool_search, retry_prompt, reflect}: noisy internal agent
//     loops whose exact iteration count we do not need in the boundary table.
//
// Demonstrates both:
//   - Raw Markov reduction P_X (exact absorption probabilities across all retry loops,
//     including leaky runs where end_time == null because a worker timed out).
//   - ConditionOnBoundarySurvival: re-normalizing P_X when you want conditional
//     success/failure rates given that a run did not time out.
func Example_langGraphTraceMarkovReduction() {
	// Realistic LangSmith JSONL trace export across 4 traces:
	//   t1: plan -> tool_search -> final_answer
	//   t2: plan -> tool_search -> retry_prompt -> tool_search -> final_answer (retry loop!)
	//   t3: plan -> tool_search -> retry_prompt (error -> failed)
	//   t4: plan -> tool_search -> reflect (end_time: null -> timed-out/leaky run!)
	const rawJSONL = `
{"id":"s1","trace_id":"t1","parent_run_id":"t1","name":"plan","run_type":"chain","start_time":"2026-04-01T12:00:00Z","end_time":"2026-04-01T12:00:01Z","error":null}
{"id":"s2","trace_id":"t1","parent_run_id":"t1","name":"tool_search","run_type":"tool","start_time":"2026-04-01T12:00:01Z","end_time":"2026-04-01T12:00:02Z","error":null}
{"id":"s3","trace_id":"t1","parent_run_id":"t1","name":"final_answer","run_type":"llm","start_time":"2026-04-01T12:00:02Z","end_time":"2026-04-01T12:00:03Z","error":null}
{"id":"s4","trace_id":"t2","parent_run_id":"t2","name":"plan","run_type":"chain","start_time":"2026-04-01T12:01:00Z","end_time":"2026-04-01T12:01:01Z","error":null}
{"id":"s5","trace_id":"t2","parent_run_id":"t2","name":"tool_search","run_type":"tool","start_time":"2026-04-01T12:01:01Z","end_time":"2026-04-01T12:01:02Z","error":null}
{"id":"s6","trace_id":"t2","parent_run_id":"t2","name":"retry_prompt","run_type":"llm","start_time":"2026-04-01T12:01:02Z","end_time":"2026-04-01T12:01:03Z","error":null}
{"id":"s7","trace_id":"t2","parent_run_id":"t2","name":"tool_search","run_type":"tool","start_time":"2026-04-01T12:01:03Z","end_time":"2026-04-01T12:01:04Z","error":null}
{"id":"s8","trace_id":"t2","parent_run_id":"t2","name":"final_answer","run_type":"llm","start_time":"2026-04-01T12:01:04Z","end_time":"2026-04-01T12:01:05Z","error":null}
{"id":"s9","trace_id":"t3","parent_run_id":"t3","name":"plan","run_type":"chain","start_time":"2026-04-01T12:02:00Z","end_time":"2026-04-01T12:02:01Z","error":null}
{"id":"s10","trace_id":"t3","parent_run_id":"t3","name":"tool_search","run_type":"tool","start_time":"2026-04-01T12:02:01Z","end_time":"2026-04-01T12:02:02Z","error":null}
{"id":"s11","trace_id":"t3","parent_run_id":"t3","name":"retry_prompt","run_type":"llm","start_time":"2026-04-01T12:02:02Z","end_time":"2026-04-01T12:02:03Z","error":"rate_limit_exceeded"}
{"id":"s12","trace_id":"t4","parent_run_id":"t4","name":"plan","run_type":"chain","start_time":"2026-04-01T12:03:00Z","end_time":"2026-04-01T12:03:01Z","error":null}
{"id":"s13","trace_id":"t4","parent_run_id":"t4","name":"tool_search","run_type":"tool","start_time":"2026-04-01T12:03:01Z","end_time":"2026-04-01T12:03:02Z","error":null}
{"id":"s14","trace_id":"t4","parent_run_id":"t4","name":"reflect","run_type":"llm","start_time":"2026-04-01T12:03:02Z","end_time":null,"error":null}
`

	nodeIDByState := map[string]graph.NodeID{
		"plan":         1,
		"final_answer": 2,
		"failed":       3,
		"tool_search":  10,
		"retry_prompt": 11,
		"reflect":      12,
	}

	runs := parseLangSmithJSONL(rawJSONL)
	events := langSmithRunsToTransitions("langgraph_prod", runs, nodeIDByState)

	window := measurement.WindowSpec{
		WindowID:        "langgraph_2026_04_01",
		StreamID:        "langgraph_prod",
		CapturingStates: graph.CapturingStates{1, 2, 3},
	}
	systemGraph, err := measurement.BuildMarkovTransitionGraph(window, events)
	if err != nil {
		panic(err)
	}

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}

	boundary, err := stateReducer.ReduceToCapturingStates(context.Background(), systemGraph)
	if err != nil {
		panic(err)
	}

	// Unconditioned probabilities reflect the leaky timed-out trace (sum < 1.0).
	pAns, _ := boundary.At(1, 2)
	pFail, _ := boundary.At(1, 3)

	// ConditionOnBoundarySurvival normalizes non-zero rows to sum to 1.0
	// (conditional outcome rates among runs that reached a terminal milestone).
	conditioned, err := reducer.ConditionOnBoundarySurvival(boundary)
	if err != nil {
		panic(err)
	}
	pAnsCond, _ := conditioned.At(1, 2)
	pFailCond, _ := conditioned.At(1, 3)

	fmt.Printf("unconditioned: P(answer)=%.2f P(fail)=%.2f P(timeout_leak)=%.2f\n",
		pAns, pFail, 1.0-pAns-pFail)
	fmt.Printf("conditioned on completion: P(answer|done)=%.2f P(fail|done)=%.2f\n",
		pAnsCond, pFailCond)
	// Output:
	// unconditioned: P(answer)=0.50 P(fail)=0.25 P(timeout_leak)=0.25
	// conditioned on completion: P(answer|done)=0.67 P(fail|done)=0.33
}

func parseLangSmithJSONL(raw string) []langSmithRunRecord {
	var runs []langSmithRunRecord
	for line := range strings.SplitSeq(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var rec langSmithRunRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			panic(err)
		}
		runs = append(runs, rec)
	}
	return runs
}

func langSmithRunsToTransitions(
	streamID string,
	runs []langSmithRunRecord,
	nodeIDByState map[string]graph.NodeID,
) []measurement.TransitionEvent {
	byTrace := make(map[string][]langSmithRunRecord)
	for _, run := range runs {
		if run.ParentRunID == nil {
			continue // skip root wrapper span
		}
		byTrace[run.TraceID] = append(byTrace[run.TraceID], run)
	}

	var events []measurement.TransitionEvent
	for _, traceRuns := range byTrace {
		slices.SortFunc(traceRuns, func(a, b langSmithRunRecord) int {
			return a.StartTime.Compare(b.StartTime)
		})
		for i := 1; i < len(traceRuns); i++ {
			prev, curr := traceRuns[i-1], traceRuns[i]
			events = append(events, measurement.TransitionEvent{
				StreamID:   streamID,
				ObservedAt: curr.StartTime,
				SourceNode: nodeIDByState[prev.Name],
				TargetNode: nodeIDByState[curr.Name],
				Weight:     1.0,
			})
		}
		last := traceRuns[len(traceRuns)-1]
		if last.Error != nil {
			events = append(events, measurement.TransitionEvent{
				StreamID:   streamID,
				ObservedAt: last.StartTime,
				SourceNode: nodeIDByState[last.Name],
				TargetNode: nodeIDByState["failed"],
				Weight:     1.0,
			})
		}
	}
	return events
}

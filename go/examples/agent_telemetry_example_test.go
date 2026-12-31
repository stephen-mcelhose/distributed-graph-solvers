package examples_test

import (
	"cmp"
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

// langSmithRunRecord mirrors the nested LangSmith / LangGraph run trace JSON schema:
// root span (id == trace_id, parent_run_id == null) -> graph node spans
// (parent_run_id == trace_id, langgraph_step) -> nested llm/tool child spans.
type langSmithRunRecord struct {
	ID            string     `json:"id"`
	TraceID       string     `json:"trace_id"`
	ParentRunID   *string    `json:"parent_run_id"`
	Name          string     `json:"name"`
	RunType       string     `json:"run_type"`
	LangGraphStep int        `json:"langgraph_step"`
	StartTime     time.Time  `json:"start_time"`
	EndTime       *time.Time `json:"end_time"`
	Error         *string    `json:"error"`
}

// Example_langGraphTraceMarkovReduction demonstrates the seam from nested
// LangSmith / LangGraph JSONL trace exports into measurement.TransitionEvent ->
// measurement.BuildMarkovTransitionGraph -> StateReducer.ReduceToCapturingStates.
//
// Seam details demonstrated:
//   - Filters out both root wrapper spans (parent_run_id == null) and nested
//     ChatOpenAI/tool sub-spans (parent_run_id != trace_id), keeping only
//     top-level graph node transitions ordered by (langgraph_step, start_time).
//   - Separates true stale timeouts (end_time == null beyond runTimeout before
//     exportCutoff) into an explicit internal sink (_timed_out_sink) so timeout
//     leakage is structurally accurate even when reflect also has succeeding runs.
//   - Guards state-name lookups so unmapped spans never silently become NodeID(0).
func Example_langGraphTraceMarkovReduction() {
	// 5 traces:
	//   t1: root + plan -> tool_search (with nested ChatOpenAI child!) -> final_answer
	//   t2: plan -> tool_search -> retry_prompt -> tool_search -> final_answer (retry loop)
	//   t3: plan -> tool_search -> retry_prompt (error -> failed)
	//   t4: plan -> tool_search -> reflect (end_time: null, stale past timeout -> _timed_out_sink)
	//   t5: plan -> tool_search -> reflect -> final_answer (proves reflect splits mass!)
	const rawJSONL = `
{"id":"t1","trace_id":"t1","parent_run_id":null,"name":"LangGraph","run_type":"chain","langgraph_step":0,"start_time":"2026-04-01T12:00:00Z","end_time":"2026-04-01T12:00:03Z","error":null}
{"id":"s1","trace_id":"t1","parent_run_id":"t1","name":"plan","run_type":"chain","langgraph_step":1,"start_time":"2026-04-01T12:00:00Z","end_time":"2026-04-01T12:00:01Z","error":null}
{"id":"s2","trace_id":"t1","parent_run_id":"t1","name":"tool_search","run_type":"chain","langgraph_step":2,"start_time":"2026-04-01T12:00:01Z","end_time":"2026-04-01T12:00:02Z","error":null}
{"id":"s2_child","trace_id":"t1","parent_run_id":"s2","name":"ChatOpenAI","run_type":"llm","langgraph_step":2,"start_time":"2026-04-01T12:00:01Z","end_time":"2026-04-01T12:00:02Z","error":null}
{"id":"s3","trace_id":"t1","parent_run_id":"t1","name":"final_answer","run_type":"chain","langgraph_step":3,"start_time":"2026-04-01T12:00:02Z","end_time":"2026-04-01T12:00:03Z","error":null}
{"id":"s4","trace_id":"t2","parent_run_id":"t2","name":"plan","run_type":"chain","langgraph_step":1,"start_time":"2026-04-01T12:01:00Z","end_time":"2026-04-01T12:01:01Z","error":null}
{"id":"s5","trace_id":"t2","parent_run_id":"t2","name":"tool_search","run_type":"chain","langgraph_step":2,"start_time":"2026-04-01T12:01:01Z","end_time":"2026-04-01T12:01:02Z","error":null}
{"id":"s6","trace_id":"t2","parent_run_id":"t2","name":"retry_prompt","run_type":"chain","langgraph_step":3,"start_time":"2026-04-01T12:01:02Z","end_time":"2026-04-01T12:01:03Z","error":null}
{"id":"s7","trace_id":"t2","parent_run_id":"t2","name":"tool_search","run_type":"chain","langgraph_step":4,"start_time":"2026-04-01T12:01:03Z","end_time":"2026-04-01T12:01:04Z","error":null}
{"id":"s8","trace_id":"t2","parent_run_id":"t2","name":"final_answer","run_type":"chain","langgraph_step":5,"start_time":"2026-04-01T12:01:04Z","end_time":"2026-04-01T12:01:05Z","error":null}
{"id":"s9","trace_id":"t3","parent_run_id":"t3","name":"plan","run_type":"chain","langgraph_step":1,"start_time":"2026-04-01T12:02:00Z","end_time":"2026-04-01T12:02:01Z","error":null}
{"id":"s10","trace_id":"t3","parent_run_id":"t3","name":"tool_search","run_type":"chain","langgraph_step":2,"start_time":"2026-04-01T12:02:01Z","end_time":"2026-04-01T12:02:02Z","error":null}
{"id":"s11","trace_id":"t3","parent_run_id":"t3","name":"retry_prompt","run_type":"chain","langgraph_step":3,"start_time":"2026-04-01T12:02:02Z","end_time":"2026-04-01T12:02:03Z","error":"rate_limit_exceeded"}
{"id":"s12","trace_id":"t4","parent_run_id":"t4","name":"plan","run_type":"chain","langgraph_step":1,"start_time":"2026-04-01T12:03:00Z","end_time":"2026-04-01T12:03:01Z","error":null}
{"id":"s13","trace_id":"t4","parent_run_id":"t4","name":"tool_search","run_type":"chain","langgraph_step":2,"start_time":"2026-04-01T12:03:01Z","end_time":"2026-04-01T12:03:02Z","error":null}
{"id":"s14","trace_id":"t4","parent_run_id":"t4","name":"reflect","run_type":"chain","langgraph_step":3,"start_time":"2026-04-01T12:03:02Z","end_time":null,"error":null}
{"id":"s15","trace_id":"t5","parent_run_id":"t5","name":"plan","run_type":"chain","langgraph_step":1,"start_time":"2026-04-01T12:04:00Z","end_time":"2026-04-01T12:04:01Z","error":null}
{"id":"s16","trace_id":"t5","parent_run_id":"t5","name":"tool_search","run_type":"chain","langgraph_step":2,"start_time":"2026-04-01T12:04:01Z","end_time":"2026-04-01T12:04:02Z","error":null}
{"id":"s17","trace_id":"t5","parent_run_id":"t5","name":"reflect","run_type":"chain","langgraph_step":3,"start_time":"2026-04-01T12:04:02Z","end_time":"2026-04-01T12:04:03Z","error":null}
{"id":"s18","trace_id":"t5","parent_run_id":"t5","name":"final_answer","run_type":"chain","langgraph_step":4,"start_time":"2026-04-01T12:04:03Z","end_time":"2026-04-01T12:04:04Z","error":null}
`

	nodeIDByState := map[string]graph.NodeID{
		"plan":            1,
		"final_answer":    2,
		"failed":          3,
		"tool_search":     10,
		"retry_prompt":    11,
		"reflect":         12,
		"_timed_out_sink": 99, // internal leaky sink (not in CapturingStates)
	}

	exportCutoff := time.Date(2026, 4, 1, 12, 10, 0, 0, time.UTC)
	runTimeout := 2 * time.Minute

	runs := parseLangSmithJSONL(rawJSONL)
	events := langSmithRunsToTransitions("langgraph_prod", runs, nodeIDByState, exportCutoff, runTimeout)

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

	pAns, _ := boundary.At(1, 2)
	pFail, _ := boundary.At(1, 3)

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
	// unconditioned: P(answer)=0.60 P(fail)=0.20 P(timeout_leak)=0.20
	// conditioned on completion: P(answer|done)=0.75 P(fail|done)=0.25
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
	exportCutoff time.Time,
	runTimeout time.Duration,
) []measurement.TransitionEvent {
	// Keep only direct graph-node children of each trace root (filtering out root
	// wrapper spans and nested ChatOpenAI/tool sub-spans).
	byTrace := make(map[string][]langSmithRunRecord)
	for _, run := range runs {
		if run.ParentRunID == nil || *run.ParentRunID != run.TraceID {
			continue
		}
		if _, ok := nodeIDByState[run.Name]; !ok {
			continue
		}
		byTrace[run.TraceID] = append(byTrace[run.TraceID], run)
	}

	var events []measurement.TransitionEvent
	for _, traceRuns := range byTrace {
		slices.SortFunc(traceRuns, func(a, b langSmithRunRecord) int {
			if c := cmp.Compare(a.LangGraphStep, b.LangGraphStep); c != 0 {
				return c
			}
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
		events = appendTerminalOutcome(events, streamID, traceRuns[len(traceRuns)-1], nodeIDByState, exportCutoff, runTimeout)
	}
	return events
}

func appendTerminalOutcome(
	events []measurement.TransitionEvent,
	streamID string,
	last langSmithRunRecord,
	nodeIDByState map[string]graph.NodeID,
	exportCutoff time.Time,
	runTimeout time.Duration,
) []measurement.TransitionEvent {
	if last.Error != nil {
		return append(events, measurement.TransitionEvent{
			StreamID:   streamID,
			ObservedAt: last.StartTime,
			SourceNode: nodeIDByState[last.Name],
			TargetNode: nodeIDByState["failed"],
			Weight:     1.0,
		})
	}
	// Only classify end_time == null as a timeout leak when stale past runTimeout;
	// recent unfinished runs are still in-flight at exportCutoff.
	if last.EndTime == nil && exportCutoff.Sub(last.StartTime) > runTimeout {
		return append(events, measurement.TransitionEvent{
			StreamID:   streamID,
			ObservedAt: exportCutoff,
			SourceNode: nodeIDByState[last.Name],
			TargetNode: nodeIDByState["_timed_out_sink"],
			Weight:     1.0,
		})
	}
	return events
}

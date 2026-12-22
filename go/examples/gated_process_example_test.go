package examples_test

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// ciWorkflowJob mirrors a real CI/CD stage-gate workflow job record (e.g., GitHub Actions
// workflow run jobs JSON: name, needs, required_artifact, is_gate, started_at, completed_at).
type ciWorkflowJob struct {
	Name             string    `json:"name"`
	Needs            []string  `json:"needs"`
	ArtifactProduced string    `json:"artifact_produced"`
	IsGate           bool      `json:"is_gate"`
	StartedAt        time.Time `json:"started_at"`
	CompletedAt      time.Time `json:"completed_at"`
}

// Example_gatedArtifactWorkflowReduction demonstrates the seam from raw CI/CD
// artifact-gated job logs into graph.SystemGraph -> StateReducer.
//
// Why X vs Y:
//   - Capturing States X (is_gate=true): mandatory artifact gates where release
//     governance checks progress ({spec_signed, build_verified, released}).
//   - Internal States Y (is_gate=false): intermediate verification jobs
//     ({unit_tests, integration_tests, fast_smoke}) collapsed out of the gate table.
//
// OperatorFamily choices (see docs/paper.md §6.1):
//   - dag_path (unit weights): exact number of independent verification routes
//     connecting SpecSigned -> BuildVerified (guaranteed det=1 on every pivot).
//   - tropical_min_plus (Experimental, elapsed minutes derived from timestamps):
//     exact minimum best-case time between gates (lossy on which subtask path won).
func Example_gatedArtifactWorkflowReduction() {
	// Raw workflow run jobs JSON where each job declares prerequisite `needs`
	// and timestamps from which elapsed duration is computed.
	const rawJobsJSON = `[
		{"name":"spec_signed",       "needs":[],                    "artifact_produced":"spec.pdf",     "is_gate":true,  "started_at":"2026-04-01T09:00:00Z","completed_at":"2026-04-01T09:00:00Z"},
		{"name":"unit_tests",        "needs":["spec_signed"],       "artifact_produced":"junit.xml",    "is_gate":false, "started_at":"2026-04-01T09:00:00Z","completed_at":"2026-04-01T09:06:00Z"},
		{"name":"integration_tests", "needs":["unit_tests"],        "artifact_produced":"it-report.xml","is_gate":false, "started_at":"2026-04-01T09:06:00Z","completed_at":"2026-04-01T09:20:00Z"},
		{"name":"fast_smoke",        "needs":["spec_signed"],       "artifact_produced":"smoke.log",    "is_gate":false, "started_at":"2026-04-01T09:00:00Z","completed_at":"2026-04-01T09:04:00Z"},
		{"name":"build_verified",    "needs":["integration_tests","fast_smoke"],"artifact_produced":"release.tar.gz","is_gate":true,"started_at":"2026-04-01T09:20:00Z","completed_at":"2026-04-01T09:22:00Z"},
		{"name":"released",          "needs":["build_verified"],    "artifact_produced":"tag-v1.2.0",   "is_gate":true,  "started_at":"2026-04-01T09:22:00Z","completed_at":"2026-04-01T09:23:00Z"}
	]`

	var jobs []ciWorkflowJob
	if err := json.Unmarshal([]byte(rawJobsJSON), &jobs); err != nil {
		panic(err)
	}

	// Thin domain seam adapter: map job names -> NodeIDs, collect gate CapturingStates,
	// and derive edge durations directly from job timestamps.
	nodeIDByJob := make(map[string]graph.NodeID, len(jobs))
	var gates graph.CapturingStates
	for i, job := range jobs {
		id := graph.NodeID(i + 1)
		nodeIDByJob[job.Name] = id
		if job.IsGate {
			gates = append(gates, id)
		}
	}

	var dagEdges, durationEdges []graph.Edge
	for _, job := range jobs {
		dstID := nodeIDByJob[job.Name]
		elapsedMinutes := job.CompletedAt.Sub(job.StartedAt).Minutes()
		for _, depName := range job.Needs {
			srcID := nodeIDByJob[depName]
			dagEdges = append(dagEdges, graph.Edge{SourceNode: srcID, TargetNode: dstID, Weight: 1.0})
			durationEdges = append(durationEdges, graph.Edge{SourceNode: srcID, TargetNode: dstID, Weight: elapsedMinutes})
		}
	}

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	dagBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "ci_gate_routes",
		OperatorFamily:  graph.OperatorFamilyAcyclicPath,
		CapturingStates: gates,
		Edges:           dagEdges,
	})
	if err != nil {
		panic(err)
	}

	durationBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "ci_gate_min_minutes",
		OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
		CapturingStates: gates,
		Edges:           durationEdges,
	})
	if err != nil {
		panic(err)
	}

	specID := nodeIDByJob["spec_signed"]
	verifiedID := nodeIDByJob["build_verified"]
	routes, _ := dagBoundary.At(specID, verifiedID)
	minMinutes, _ := durationBoundary.At(specID, verifiedID)

	// Thorough path = 6 + 14 + 2 = 22 min; fast-track path = 4 + 2 = 6 min.
	fmt.Printf("spec_signed -> build_verified: routes=%.0f, best_case_duration=%.0f min\n", routes, minMinutes)
	// Output:
	// spec_signed -> build_verified: routes=2, best_case_duration=6 min
}

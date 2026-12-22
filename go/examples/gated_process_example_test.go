package examples_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// ciWorkflowJob represents a joined workflow-DAG + run-telemetry record
// (static workflow YAML `needs` + release-gate policy tags joined with CI run
// active execution timestamps; queue/approval wait times are excluded here).
type ciWorkflowJob struct {
	Name             string    `json:"name"`
	Needs            []string  `json:"needs"`
	ArtifactProduced string    `json:"artifact_produced"`
	IsGate           bool      `json:"is_gate"`
	StartedAt        time.Time `json:"started_at"`
	CompletedAt      time.Time `json:"completed_at"`
}

type workflowEdgeSets struct {
	gateNames       []string
	gates           graph.CapturingStates
	dagEdges        []graph.Edge
	negatedDurEdges []graph.Edge // negated durations on DAG: min(-w) == -max(w) (critical path!)
}

// Example_gatedArtifactWorkflowReduction demonstrates the seam from joined CI/CD
// artifact-gated job records into graph.SystemGraph -> StateReducer.
//
// Why X vs Y:
//   - Capturing States X (is_gate=true): mandatory artifact gates where release
//     governance tracks progress ({spec_signed, build_verified, released}).
//   - Internal States Y (is_gate=false): intermediate verification jobs
//     ({unit_tests, integration_tests, fast_smoke}) collapsed out of the gate DAG.
//
// Critical DevOps modeling note:
//   - In CI/CD, `needs: ["integration_tests", "fast_smoke"]` is an AND-join barrier,
//     NOT an OR-choice — build_verified cannot start until BOTH finish (22 min, not 6 min).
//   - Because our graph is acyclic (no negative cycles), negating job durations
//     turns tropical_min_plus into exact max-plus critical-path duration!
func Example_gatedArtifactWorkflowReduction() {
	const rawJobsJSON = `[
		{"name":"spec_signed",       "needs":[],                                "artifact_produced":"spec.pdf",     "is_gate":true,  "started_at":"2026-04-01T09:00:00Z","completed_at":"2026-04-01T09:00:00Z"},
		{"name":"unit_tests",        "needs":["spec_signed"],                   "artifact_produced":"junit.xml",    "is_gate":false, "started_at":"2026-04-01T09:00:00Z","completed_at":"2026-04-01T09:06:00Z"},
		{"name":"integration_tests", "needs":["unit_tests"],                    "artifact_produced":"it-report.xml","is_gate":false, "started_at":"2026-04-01T09:06:00Z","completed_at":"2026-04-01T09:20:00Z"},
		{"name":"fast_smoke",        "needs":["spec_signed"],                   "artifact_produced":"smoke.log",    "is_gate":false, "started_at":"2026-04-01T09:00:00Z","completed_at":"2026-04-01T09:04:00Z"},
		{"name":"build_verified",    "needs":["integration_tests","fast_smoke"],"artifact_produced":"release.tar.gz","is_gate":true, "started_at":"2026-04-01T09:20:00Z","completed_at":"2026-04-01T09:22:00Z"},
		{"name":"released",          "needs":["build_verified"],                "artifact_produced":"tag-v1.2.0",   "is_gate":true,  "started_at":"2026-04-01T09:22:00Z","completed_at":"2026-04-01T09:23:00Z"}
	]`

	workflow := buildWorkflowEdgeSets(parseCIWorkflowJSON(rawJobsJSON))

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	dagBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "ci_gate_required_chains",
		OperatorFamily:  graph.OperatorFamilyAcyclicPath,
		CapturingStates: workflow.gates,
		Edges:           workflow.dagEdges,
	})
	if err != nil {
		panic(err)
	}

	criticalPathBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "ci_gate_critical_path_minutes",
		OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
		CapturingStates: workflow.gates,
		Edges:           workflow.negatedDurEdges,
	})
	if err != nil {
		panic(err)
	}

	printReducedGateDAG(workflow.gateNames, workflow.gates, dagBoundary, criticalPathBoundary)
	// Output:
	// spec_signed -> build_verified (required_chains=2, critical_path=22 min)
	// build_verified -> released (required_chains=1, critical_path=1 min)
}

func parseCIWorkflowJSON(raw string) []ciWorkflowJob {
	var jobs []ciWorkflowJob
	if err := json.Unmarshal([]byte(raw), &jobs); err != nil {
		panic(err)
	}
	return jobs
}

func buildWorkflowEdgeSets(jobs []ciWorkflowJob) workflowEdgeSets {
	nodeIDByJob := make(map[string]graph.NodeID, len(jobs))
	var result workflowEdgeSets
	for i, job := range jobs {
		id := graph.NodeID(i + 1)
		nodeIDByJob[job.Name] = id
		if job.IsGate {
			result.gateNames = append(result.gateNames, job.Name)
			result.gates = append(result.gates, id)
		}
	}

	for _, job := range jobs {
		dstID := nodeIDByJob[job.Name]
		elapsedMinutes := job.CompletedAt.Sub(job.StartedAt).Minutes()
		for _, depName := range job.Needs {
			srcID, ok := nodeIDByJob[depName]
			if !ok {
				panic(fmt.Sprintf("job %q references unknown dependency %q", job.Name, depName))
			}
			result.dagEdges = append(result.dagEdges, graph.Edge{
				SourceNode: srcID,
				TargetNode: dstID,
				Weight:     1.0,
			})
			// Negating weights on a DAG computes max-plus critical path via min-plus.
			result.negatedDurEdges = append(result.negatedDurEdges, graph.Edge{
				SourceNode: srcID,
				TargetNode: dstID,
				Weight:     -elapsedMinutes,
			})
		}
	}
	return result
}

func printReducedGateDAG(
	gateNames []string,
	gates graph.CapturingStates,
	dagBoundary graph.BoundaryOperator,
	criticalPathBoundary graph.BoundaryOperator,
) {
	for i, srcID := range gates {
		for j, dstID := range gates {
			requiredChains, _ := dagBoundary.At(srcID, dstID)
			negCriticalPath, _ := criticalPathBoundary.At(srcID, dstID)
			if requiredChains > 0 && !math.IsInf(negCriticalPath, 1) {
				fmt.Printf("%s -> %s (required_chains=%.0f, critical_path=%.0f min)\n",
					gateNames[i], gateNames[j], requiredChains, -negCriticalPath)
			}
		}
	}
}

package examples_test

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

// relateEdgeRecord mirrors a Cypher export from the RelateDB Dependency Analysis
// cookbook ("Trace how vulnerabilities reach your app", https://relatedb.ai/cookbook):
//
//	MATCH (a)-[r:DEPENDS_ON|AFFECTED_BY]->(b)
//	RETURN a.key AS src, coalesce(b.key, b.id) AS dst, type(r) AS rel
type relateEdgeRecord struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
	Rel string `json:"rel"`
}

// Example_relateDBDependencyReduction demonstrates the seam from a RelateDB
// acyclic dependency export (resolved lockfile tree or SCC-condensed graph;
// circular DEPENDS_ON edges must be broken before using dag_path) into
// graph.SystemGraph -> StateReducer.
//
// Why X vs Y:
//   - Capturing States X = {express@4.18.2, legacy-proxy@0.9.0, GHSA-37ch-88jc-xwx2}:
//     our direct dependencies (actionable upgrade levers) plus the CVE advisory.
//   - Internal States Y = deeper transitive packages ({router@1.3.8, path-to-regexp@0.1.7})
//     collapsed out of the remediation table.
//
// OperatorFamily choices (see docs/paper.md §6.1):
//   - dag_path (unit weights): counts transitive exposure paths from each direct
//     dependency to the CVE so AppSec sees every direct lever that must be upgraded.
//   - tropical_min_plus (Experimental): DEPENDS_ON = 1.0 hop, AFFECTED_BY = 0.0
//     (advisory attachment is not a package hop), giving true dependency depth.
func Example_relateDBDependencyReduction() {
	const rawExportJSON = `[
		{"src": "app@1.0.0",            "dst": "express@4.18.2",       "rel": "DEPENDS_ON"},
		{"src": "express@4.18.2",       "dst": "router@1.3.8",         "rel": "DEPENDS_ON"},
		{"src": "router@1.3.8",         "dst": "path-to-regexp@0.1.7", "rel": "DEPENDS_ON"},
		{"src": "app@1.0.0",            "dst": "legacy-proxy@0.9.0",   "rel": "DEPENDS_ON"},
		{"src": "legacy-proxy@0.9.0",   "dst": "path-to-regexp@0.1.7", "rel": "DEPENDS_ON"},
		{"src": "path-to-regexp@0.1.7", "dst": "GHSA-37ch-88jc-xwx2",  "rel": "AFFECTED_BY"}
	]`

	nodeIDByKey, dagEdges, hopEdges := buildDependencyEdgeSets(parseRelateExportJSON(rawExportJSON))
	directDeps := []string{"express@4.18.2", "legacy-proxy@0.9.0"}
	advisoryID := nodeIDByKey["GHSA-37ch-88jc-xwx2"]

	capturing := graph.CapturingStates{
		nodeIDByKey["express@4.18.2"],
		nodeIDByKey["legacy-proxy@0.9.0"],
		advisoryID,
	}

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	dagBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "relatedb_cve_paths",
		OperatorFamily:  graph.OperatorFamilyAcyclicPath,
		CapturingStates: capturing,
		Edges:           dagEdges,
	})
	if err != nil {
		panic(err)
	}

	hopBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "relatedb_cve_hops",
		OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
		CapturingStates: capturing,
		Edges:           hopEdges,
	})
	if err != nil {
		panic(err)
	}

	// Actionable triage: inspect every direct dependency that reaches the CVE.
	for _, dep := range directDeps {
		depID := nodeIDByKey[dep]
		paths, _ := dagBoundary.At(depID, advisoryID)
		minDepHops, _ := hopBoundary.At(depID, advisoryID)
		fmt.Printf("%s -> GHSA-37ch-88jc-xwx2: paths=%.0f, min_dep_hops=%.0f\n", dep, paths, minDepHops)
	}
	// Output:
	// express@4.18.2 -> GHSA-37ch-88jc-xwx2: paths=1, min_dep_hops=2
	// legacy-proxy@0.9.0 -> GHSA-37ch-88jc-xwx2: paths=1, min_dep_hops=1
}

func parseRelateExportJSON(raw string) []relateEdgeRecord {
	var records []relateEdgeRecord
	if err := json.Unmarshal([]byte(raw), &records); err != nil {
		panic(err)
	}
	return records
}

func buildDependencyEdgeSets(
	records []relateEdgeRecord,
) (map[string]graph.NodeID, []graph.Edge, []graph.Edge) {
	nodeIDByKey := make(map[string]graph.NodeID)
	nextID := graph.NodeID(1)
	intern := func(key string) graph.NodeID {
		if id, ok := nodeIDByKey[key]; ok {
			return id
		}
		id := nextID
		nextID++
		nodeIDByKey[key] = id
		return id
	}

	dagEdges := make([]graph.Edge, 0, len(records))
	hopEdges := make([]graph.Edge, 0, len(records))
	for _, rec := range records {
		srcID := intern(rec.Src)
		dstID := intern(rec.Dst)

		// dag_path multiplies along paths -> 1.0 for both DEPENDS_ON and AFFECTED_BY.
		dagEdges = append(dagEdges, graph.Edge{SourceNode: srcID, TargetNode: dstID, Weight: 1.0})

		// tropical_min_plus adds along paths -> AFFECTED_BY is 0.0 hops (metadata link).
		hopWeight := 1.0
		if rec.Rel == "AFFECTED_BY" {
			hopWeight = 0.0
		}
		hopEdges = append(hopEdges, graph.Edge{SourceNode: srcID, TargetNode: dstID, Weight: hopWeight})
	}
	return nodeIDByKey, dagEdges, hopEdges
}

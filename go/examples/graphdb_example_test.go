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
//	(:Version {key})-[:DEPENDS_ON]->(:Version {key})
//	(:Version {key})-[:AFFECTED_BY]->(:Advisory {id, cvss3})
type relateEdgeRecord struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
	Rel string `json:"rel"`
}

// Example_relateDBDependencyReduction demonstrates the seam from a RelateDB
// dependency & advisory export into graph.SystemGraph -> StateReducer.
//
// Why X vs Y:
//   - Capturing States X = {app@1.0.0, GHSA-37ch-88jc-xwx2}: the application root
//     and the CVE advisory we alert on.
//   - Internal States Y = transitive packages between them (express, router,
//     path-to-regexp, legacy-proxy).
//
// OperatorFamily choices (see docs/paper.md §6.1):
//   - dag_path (unit edge weights): exact count of distinct dependency paths from
//     app -> advisory (tells you whether removing 1 intermediate package eliminates
//     exposure or if a second transitive route still reaches the CVE).
//   - tropical_min_plus (Experimental, unit hop weights): exact shortest hop depth
//     from app -> advisory (lossy on which specific intermediate package was used).
func Example_relateDBDependencyReduction() {
	// Raw JSON export from RelateDB Cypher:
	// MATCH (a)-[r:DEPENDS_ON|AFFECTED_BY]->(b) RETURN a.key AS src, b.key AS dst, type(r) AS rel
	const rawExportJSON = `[
		{"src": "app@1.0.0",           "dst": "express@4.18.2",      "rel": "DEPENDS_ON"},
		{"src": "express@4.18.2",      "dst": "router@1.3.8",        "rel": "DEPENDS_ON"},
		{"src": "router@1.3.8",        "dst": "path-to-regexp@0.1.7","rel": "DEPENDS_ON"},
		{"src": "app@1.0.0",           "dst": "legacy-proxy@0.9.0",  "rel": "DEPENDS_ON"},
		{"src": "legacy-proxy@0.9.0",  "dst": "path-to-regexp@0.1.7","rel": "DEPENDS_ON"},
		{"src": "path-to-regexp@0.1.7","dst": "GHSA-37ch-88jc-xwx2", "rel": "AFFECTED_BY"}
	]`

	nodeIDByKey, edges := buildDependencyEdges(parseRelateExportJSON(rawExportJSON))
	appID := nodeIDByKey["app@1.0.0"]
	advisoryID := nodeIDByKey["GHSA-37ch-88jc-xwx2"]
	capturing := graph.CapturingStates{appID, advisoryID}

	stateReducer, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

	// 1. dag_path: count every distinct transitive exposure path (raw direct edge = 0!).
	dagBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "relatedb_cve_paths",
		OperatorFamily:  graph.OperatorFamilyAcyclicPath,
		CapturingStates: capturing,
		Edges:           edges,
	})
	if err != nil {
		panic(err)
	}
	exposurePaths, _ := dagBoundary.At(appID, advisoryID)

	// 2. tropical_min_plus (Experimental): minimum hop depth to the advisory.
	hopBoundary, err := stateReducer.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "relatedb_cve_hops",
		OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
		CapturingStates: capturing,
		Edges:           edges,
	})
	if err != nil {
		panic(err)
	}
	minHops, _ := hopBoundary.At(appID, advisoryID)

	// Actionable decision: 2 distinct paths exist (via express AND legacy-proxy),
	// so upgrading only express will NOT clear GHSA-37ch-88jc-xwx2.
	fmt.Printf("app -> GHSA-37ch-88jc-xwx2: distinct_paths=%.0f, min_hops=%.0f (patching 1 route insufficient=%v)\n",
		exposurePaths, minHops, exposurePaths > 1)
	// Output:
	// app -> GHSA-37ch-88jc-xwx2: distinct_paths=2, min_hops=3 (patching 1 route insufficient=true)
}

func parseRelateExportJSON(raw string) []relateEdgeRecord {
	var records []relateEdgeRecord
	if err := json.Unmarshal([]byte(raw), &records); err != nil {
		panic(err)
	}
	return records
}

func buildDependencyEdges(records []relateEdgeRecord) (map[string]graph.NodeID, []graph.Edge) {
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

	edges := make([]graph.Edge, 0, len(records))
	for _, rec := range records {
		edges = append(edges, graph.Edge{
			SourceNode: intern(rec.Src),
			TargetNode: intern(rec.Dst),
			Weight:     1.0,
		})
	}
	return nodeIDByKey, edges
}

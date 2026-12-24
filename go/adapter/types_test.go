package adapter_test

import (
	"fmt"
	"sync"
	"testing"

	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

func TestNodeRegistry_Properties(t *testing.T) {
	t.Run("MUST reject empty pre-registered node names", func(t *testing.T) {
		if _, err := adapter.NewNodeRegistry(map[string]graph.NodeID{"": 1}); err == nil {
			t.Fatal("expected error for empty node name")
		}
	})

	t.Run("MUST reject non-positive pre-registered node IDs", func(t *testing.T) {
		for _, badID := range []graph.NodeID{0, -1, -42} {
			if _, err := adapter.NewNodeRegistry(map[string]graph.NodeID{"svc": badID}); err == nil {
				t.Fatalf("expected error for non-positive node ID %d", badID)
			}
		}
	})

	t.Run("MUST reject duplicate pre-registered node IDs assigned to distinct names", func(t *testing.T) {
		_, err := adapter.NewNodeRegistry(map[string]graph.NodeID{
			"gateway": 1,
			"worker":  1,
		})
		if err == nil {
			t.Fatal("expected error for duplicate node ID")
		}
	})

	t.Run("MUST reject empty node names in Resolve", func(t *testing.T) {
		reg, err := adapter.NewNodeRegistry(nil)
		if err != nil {
			t.Fatalf("NewNodeRegistry: %v", err)
		}
		if _, err := reg.Resolve(""); err == nil {
			t.Fatal("expected error for empty name in Resolve")
		}
	})

	t.Run("MUST preserve pre-registered NodeIDs and reverse lookup names", func(t *testing.T) {
		reg, err := adapter.NewNodeRegistry(map[string]graph.NodeID{
			"ingress": 10,
			"egress":  20,
		})
		if err != nil {
			t.Fatalf("NewNodeRegistry: %v", err)
		}
		id, err := reg.Resolve("ingress")
		if err != nil || id != 10 {
			t.Fatalf("got (%d, %v), want (10, nil)", id, err)
		}
		name, ok := reg.Name(20)
		if !ok || name != "egress" {
			t.Fatalf("got (%q, %v), want (egress, true)", name, ok)
		}
	})

	t.Run("MUST isolate mutations on Clone from the original registry", func(t *testing.T) {
		orig, _ := adapter.NewNodeRegistry(map[string]graph.NodeID{"ingress": 1})
		cloned := orig.Clone()
		id, err := cloned.Resolve("dynamic_worker")
		if err != nil {
			t.Fatalf("cloned.Resolve: %v", err)
		}
		if _, ok := orig.Name(id); ok {
			t.Fatal("mutating cloned registry leaked into original")
		}
	})

	t.Run("MUST handle nil receiver safely and support concurrent Resolve calls without data races", func(t *testing.T) {
		var nilReg *adapter.NodeRegistry
		if _, err := nilReg.Resolve("svc"); err == nil {
			t.Fatal("expected error resolving on nil registry")
		}
		if _, ok := nilReg.Name(1); ok {
			t.Fatal("expected false Name lookup on nil registry")
		}
		if cloned := nilReg.Clone(); cloned == nil {
			t.Fatal("expected non-nil empty registry from nil.Clone()")
		}

		reg, _ := adapter.NewNodeRegistry(nil)
		var wg sync.WaitGroup
		for g := range 8 {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				for i := range 25 {
					name := fmt.Sprintf("svc_%d_%d", worker%3, i%5)
					id, err := reg.Resolve(name)
					if err != nil || id <= 0 {
						t.Errorf("concurrent Resolve(%q) = (%d, %v)", name, id, err)
					}
					_, _ = reg.Name(id)
				}
			}(g)
		}
		wg.Wait()
	})
}

func TestObjective_Properties(t *testing.T) {
	t.Run("MUST report true only for supported telemetry objectives", func(t *testing.T) {
		for _, obj := range []adapter.Objective{
			adapter.ObjectiveCount,
			adapter.ObjectiveDurationMS,
			adapter.ObjectiveTokenCost,
			adapter.ObjectiveErrorRate,
		} {
			if !obj.IsValid() {
				t.Fatalf("expected %q to be valid", obj)
			}
		}
		for _, bad := range []adapter.Objective{"", "latency", "unknown"} {
			if bad.IsValid() {
				t.Fatalf("expected %q to be invalid", bad)
			}
		}
	})
}

func TestNodeRegistry_Invariants(t *testing.T) {
	t.Run("MUST assign identical positive NodeIDs regardless of span arrival order", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			names := rapid.SliceOfNDistinct(
				rapid.StringMatching(`[a-z][a-z0-9_-]{1,12}`),
				2, 12,
				func(s string) string { return s },
			).Draw(t, "names")

			regForward, err := adapter.NewNodeRegistry(nil)
			if err != nil {
				t.Fatal(err)
			}
			regReverse, err := adapter.NewNodeRegistry(nil)
			if err != nil {
				t.Fatal(err)
			}

			forwardIDs := make(map[string]graph.NodeID, len(names))
			for _, name := range names {
				id, err := regForward.Resolve(name)
				if err != nil {
					t.Fatalf("Resolve(%q): %v", name, err)
				}
				if id <= 0 {
					t.Fatalf("Resolve(%q) returned non-positive ID %d", name, id)
				}
				forwardIDs[name] = id
			}

			for i := len(names) - 1; i >= 0; i-- {
				name := names[i]
				id, err := regReverse.Resolve(name)
				if err != nil {
					t.Fatalf("reverse Resolve(%q): %v", name, err)
				}
				if id != forwardIDs[name] {
					t.Fatalf("order-dependent NodeID for %q: forward=%d reverse=%d", name, forwardIDs[name], id)
				}
				gotName, ok := regReverse.Name(id)
				if !ok || gotName != name {
					t.Fatalf("Name(%d) = (%q, %v), want (%q, true)", id, gotName, ok, name)
				}
			}
		})
	})
}

package detector_test

import (
	"context"
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter/otel"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/detector"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func openMigratedTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join("..", "..", "migrations", "000*.sql"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("glob migrations: %v (found %d)", err, len(matches))
	}
	for _, path := range matches {
		sqlBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read migration %s: %v", path, err)
		}
		if _, err := db.Exec(string(sqlBytes)); err != nil {
			t.Fatalf("apply migration %s: %v", path, err)
		}
	}
	return db
}

func TestPathShiftDetector_Properties(t *testing.T) {
	t.Run("MUST reject invalid PathShiftConfig on construction", func(t *testing.T) {
		if _, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
			Aggregation: measurement.AggregateMean,
		}); err == nil {
			t.Fatal("expected error for empty DetectorID")
		}
		if _, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
			DetectorID:  "d1",
			Aggregation: measurement.EdgeAggregation("invalid"),
		}); err == nil {
			t.Fatal("expected error for unsupported Aggregation")
		}
		for _, bad := range []float64{-1.0, math.NaN(), math.Inf(1)} {
			if _, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
				DetectorID:          "d1",
				Aggregation:         measurement.AggregateMean,
				RegressionThreshold: bad,
			}); err == nil {
				t.Fatalf("expected error for RegressionThreshold=%v", bad)
			}
		}
	})

	t.Run("MUST suppress proposals when NodeMetrics fail HygienePolicy completeness threshold", func(t *testing.T) {
		d, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
			DetectorID:          "det_hygiene",
			Aggregation:         measurement.AggregateMean,
			RegressionThreshold: 5.0,
			Hygiene:             detector.DefaultHygienePolicy(),
		})
		if err != nil {
			t.Fatal(err)
		}

		reg, _ := adapter.NewNodeRegistry(map[string]graph.NodeID{"ingress": 1, "worker": 2, "egress": 3})
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}}
		t0 := time.Unix(100, 0).UTC()

		// Establish clean baseline (100% completeness: all 2 channels present at t0).
		cleanBaseline := adapter.NormalizedBatch{
			Window:   win,
			Registry: reg,
			Transitions: []measurement.TransitionEvent{
				{StreamID: "s1", ObservedAt: t0, SourceNode: 1, TargetNode: 2, Weight: 10},
				{StreamID: "s1", ObservedAt: t0, SourceNode: 2, TargetNode: 3, Weight: 10},
			},
			NodeMetrics: []measurement.NodeMetricEvent{
				{StreamID: "s1", ObservedAt: t0, Node: 1, MetricName: otel.MetricSelfTimeMS, Value: 1},
				{StreamID: "s1", ObservedAt: t0, Node: 2, MetricName: otel.MetricSelfTimeMS, Value: 2},
			},
		}
		if props, err := d.Evaluate(context.Background(), cleanBaseline); err != nil || len(props) != 0 {
			t.Fatalf("baseline Evaluate = (%v, %v), want (empty, nil)", props, err)
		}

		// Ragged regression window: 2 distinct timestamps, each missing one channel -> 0% completeness (< 0.8).
		raggedRegressed := adapter.NormalizedBatch{
			Window:   measurement.WindowSpec{WindowID: "w2", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}},
			Registry: reg,
			Transitions: []measurement.TransitionEvent{
				{StreamID: "s1", ObservedAt: t0, SourceNode: 1, TargetNode: 2, Weight: 500},
				{StreamID: "s1", ObservedAt: t0, SourceNode: 2, TargetNode: 3, Weight: 500},
			},
			NodeMetrics: []measurement.NodeMetricEvent{
				{StreamID: "s1", ObservedAt: t0, Node: 1, MetricName: otel.MetricSelfTimeMS, Value: 1},
				{StreamID: "s1", ObservedAt: t0.Add(time.Second), Node: 2, MetricName: otel.MetricSelfTimeMS, Value: 2},
			},
		}
		props, err := d.Evaluate(context.Background(), raggedRegressed)
		if err != nil {
			t.Fatalf("ragged Evaluate: %v", err)
		}
		if len(props) != 0 {
			t.Fatalf("expected hygiene gate to suppress proposals on ragged window, got %+v", props)
		}

		// Empty NodeMetrics with RequireCleanWindow=true MUST also be suppressed.
		emptyMetrics := raggedRegressed
		emptyMetrics.NodeMetrics = nil
		if props, err := d.Evaluate(context.Background(), emptyMetrics); err != nil || len(props) != 0 {
			t.Fatalf("expected empty NodeMetrics to be suppressed, got (%+v, %v)", props, err)
		}
	})

	t.Run("MUST emit a CalibrationProposal when a finite baseline route becomes unreachable (+Inf)", func(t *testing.T) {
		d, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
			DetectorID:          "det_outage",
			Aggregation:         measurement.AggregateMean,
			RegressionThreshold: 10.0,
			Hygiene:             detector.HygienePolicy{RequireCleanWindow: false},
		})
		if err != nil {
			t.Fatal(err)
		}
		reg, _ := adapter.NewNodeRegistry(map[string]graph.NodeID{"gw": 1, "svc": 2, "db": 3})
		win := measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}}

		w1 := adapter.NormalizedBatch{
			Window:   win,
			Registry: reg,
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 2, Weight: 5},
				{SourceNode: 2, TargetNode: 3, Weight: 5},
			},
		}
		_, _ = d.Evaluate(context.Background(), w1)

		// Link 2->3 severed: 1->3 becomes +Inf.
		w2 := adapter.NormalizedBatch{
			Window:      measurement.WindowSpec{WindowID: "w2", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}},
			Registry:    reg,
			Transitions: []measurement.TransitionEvent{{SourceNode: 1, TargetNode: 2, Weight: 5}},
		}
		props, err := d.Evaluate(context.Background(), w2)
		if err != nil || len(props) != 1 || props[0].TargetKnob != "route:gw->db" {
			t.Fatalf("expected outage proposal for route:gw->db, got (%+v, %v)", props, err)
		}
	})

	t.Run("MUST emit boundary-attributed CalibrationProposal when folded sojourn path cost regresses beyond threshold", func(t *testing.T) {
		d, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
			DetectorID:          "det_latency",
			Aggregation:         measurement.AggregateMean,
			IncludeSojourn:      true,
			RegressionThreshold: 10.0,
			Hygiene:             detector.HygienePolicy{RequireCleanWindow: false},
		})
		if err != nil {
			t.Fatal(err)
		}

		reg, _ := adapter.NewNodeRegistry(map[string]graph.NodeID{"gateway": 1, "planner": 2, "responder": 3})
		t0 := time.Unix(200, 0).UTC()

		// Baseline: 1->2 (5ms + 10ms sojourn) + 2->3 (5ms + 0ms) = 20ms.
		w1 := adapter.NormalizedBatch{
			Window:   measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}},
			Registry: reg,
			Transitions: []measurement.TransitionEvent{
				{StreamID: "s1", ObservedAt: t0, SourceNode: 1, TargetNode: 2, Weight: 5},
				{StreamID: "s1", ObservedAt: t0, SourceNode: 2, TargetNode: 3, Weight: 5},
			},
			NodeMetrics: []measurement.NodeMetricEvent{
				{StreamID: "s1", ObservedAt: t0, Node: 2, MetricName: otel.MetricSelfTimeMS, Value: 10},
			},
		}
		if props, err := d.Evaluate(context.Background(), w1); err != nil || len(props) != 0 {
			t.Fatalf("w1 Evaluate = (%v, %v), want (empty, nil)", props, err)
		}

		// Regressed: planner sojourn spikes from 10ms to 40ms -> total 50ms (+30ms > 10ms).
		w2 := adapter.NormalizedBatch{
			Window:   measurement.WindowSpec{WindowID: "w2", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 3}},
			Registry: reg,
			Transitions: []measurement.TransitionEvent{
				{StreamID: "s1", ObservedAt: t0, SourceNode: 1, TargetNode: 2, Weight: 5},
				{StreamID: "s1", ObservedAt: t0, SourceNode: 2, TargetNode: 3, Weight: 5},
			},
			NodeMetrics: []measurement.NodeMetricEvent{
				{StreamID: "s1", ObservedAt: t0, Node: 2, MetricName: otel.MetricSelfTimeMS, Value: 40},
			},
		}
		props, err := d.Evaluate(context.Background(), w2)
		if err != nil {
			t.Fatalf("w2 Evaluate: %v", err)
		}
		if len(props) != 1 {
			t.Fatalf("got %d proposals, want 1: %+v", len(props), props)
		}
		if props[0].TargetKnob != "route:gateway->responder" {
			t.Fatalf("TargetKnob = %q, want route:gateway->responder", props[0].TargetKnob)
		}
		if math.Abs(props[0].SuggestedDelta-30.0) > 1e-9 {
			t.Fatalf("SuggestedDelta = %v, want 30.0", props[0].SuggestedDelta)
		}
	})
}

func TestRegimeShiftDetector_Properties(t *testing.T) {
	t.Run("MUST reject empty DetectorID in NewRegimeShiftDetector", func(t *testing.T) {
		if _, err := detector.NewRegimeShiftDetector(detector.RegimeShiftConfig{}); err == nil {
			t.Fatal("expected error for empty DetectorID")
		}
	})

	t.Run("MUST emit a CalibrationProposal when dominant MAP CapturingState shifts across windows", func(t *testing.T) {
		d, err := detector.NewRegimeShiftDetector(detector.RegimeShiftConfig{
			DetectorID: "det_regime",
			Hygiene:    detector.HygienePolicy{RequireCleanWindow: false},
		})
		if err != nil {
			t.Fatal(err)
		}
		reg, _ := adapter.NewNodeRegistry(map[string]graph.NodeID{"healthy": 1, "degraded": 2, "retry_loop": 3})

		// Window 1: strong flow into "healthy" (1).
		w1 := adapter.NormalizedBatch{
			Window:   measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 2}},
			Registry: reg,
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 1, Weight: 9},
				{SourceNode: 1, TargetNode: 3, Weight: 1},
				{SourceNode: 3, TargetNode: 1, Weight: 9},
				{SourceNode: 3, TargetNode: 2, Weight: 1},
				{SourceNode: 2, TargetNode: 1, Weight: 8},
				{SourceNode: 2, TargetNode: 2, Weight: 2},
			},
		}
		props1, err := d.Evaluate(context.Background(), w1)
		if err != nil || len(props1) != 0 {
			t.Fatalf("w1 Evaluate = (%+v, %v), want (empty, nil)", props1, err)
		}

		// Window 2: regime flips strongly toward "degraded" (2).
		w2 := adapter.NormalizedBatch{
			Window:   measurement.WindowSpec{WindowID: "w2", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 2}},
			Registry: reg,
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 2, Weight: 9},
				{SourceNode: 1, TargetNode: 1, Weight: 1},
				{SourceNode: 2, TargetNode: 2, Weight: 9},
				{SourceNode: 2, TargetNode: 1, Weight: 1},
			},
		}
		props2, err := d.Evaluate(context.Background(), w2)
		if err != nil {
			t.Fatalf("w2 Evaluate: %v", err)
		}
		if len(props2) != 1 || props2[0].TargetKnob != "regime:healthy->degraded" {
			t.Fatalf("got proposals %+v, want single proposal targeting regime:healthy->degraded", props2)
		}
	})

	t.Run("MUST reset state cleanly without false shift when CapturingStates change or likelihood collapses", func(t *testing.T) {
		d, err := detector.NewRegimeShiftDetector(detector.RegimeShiftConfig{
			DetectorID: "det_regime_reset",
			Hygiene:    detector.HygienePolicy{RequireCleanWindow: false},
		})
		if err != nil {
			t.Fatal(err)
		}
		w1 := adapter.NormalizedBatch{
			Window: measurement.WindowSpec{WindowID: "w1", StreamID: "s1", CapturingStates: graph.CapturingStates{1, 2}},
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 1, Weight: 9},
				{SourceNode: 2, TargetNode: 1, Weight: 9},
			},
		}
		_, _ = d.Evaluate(context.Background(), w1)

		// Reordered CapturingStates MUST reset baseline instead of comparing mismatched indices.
		wReordered := adapter.NormalizedBatch{
			Window: measurement.WindowSpec{WindowID: "w2", StreamID: "s1", CapturingStates: graph.CapturingStates{2, 1}},
			Transitions: []measurement.TransitionEvent{
				{SourceNode: 2, TargetNode: 2, Weight: 9},
				{SourceNode: 1, TargetNode: 2, Weight: 9},
			},
		}
		if props, err := d.Evaluate(context.Background(), wReordered); err != nil || len(props) != 0 {
			t.Fatalf("expected zero proposals on CapturingStates reorder, got (%+v, %v)", props, err)
		}
	})
}

func TestRegimeShiftDetector_Invariants(t *testing.T) {
	t.Run("MUST emit zero proposals across repeated stationary windows favoring the same CapturingState", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			stay := rapid.Float64Range(6.0, 20.0).Draw(t, "stay")
			leave := rapid.Float64Range(0.5, 2.0).Draw(t, "leave")

			d, err := detector.NewRegimeShiftDetector(detector.RegimeShiftConfig{
				DetectorID: "det_stationary",
				Hygiene:    detector.HygienePolicy{RequireCleanWindow: false},
			})
			if err != nil {
				t.Fatal(err)
			}
			batch := adapter.NormalizedBatch{
				Window: measurement.WindowSpec{WindowID: "w", StreamID: "s", CapturingStates: graph.CapturingStates{1, 2}},
				Transitions: []measurement.TransitionEvent{
					{SourceNode: 1, TargetNode: 1, Weight: stay},
					{SourceNode: 1, TargetNode: 2, Weight: leave},
					{SourceNode: 2, TargetNode: 1, Weight: stay},
					{SourceNode: 2, TargetNode: 2, Weight: leave},
				},
			}
			for step := range 3 {
				props, err := d.Evaluate(context.Background(), batch)
				if err != nil {
					t.Fatalf("step %d: %v", step, err)
				}
				if len(props) != 0 {
					t.Fatalf("stationary window step %d emitted unexpected shift: %+v", step, props)
				}
			}
		})
	})
}

func TestSQLiteCalibrationStore_Properties(t *testing.T) {
	t.Run("MUST reject nil *sql.DB, invalid detector metadata, and invalid proposals", func(t *testing.T) {
		if _, err := detector.NewSQLiteCalibrationStore(nil); err == nil {
			t.Fatal("expected error for nil *sql.DB")
		}
		db := openMigratedTestDB(t)
		store, err := detector.NewSQLiteCalibrationStore(db)
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		if err := store.RegisterDetector(ctx, "", detector.SemiringTropicalMinPlus, nil); err == nil {
			t.Fatal("expected error for empty detector ID")
		}
		if err := store.RegisterDetector(ctx, "d1", detector.SemiringType("bogus"), nil); err == nil {
			t.Fatal("expected error for invalid semiring_type")
		}
		if _, err := store.RecordProposal(ctx, detector.CalibrationProposal{
			DetectorID:     "d1",
			TargetKnob:     "route:a->b",
			SuggestedDelta: math.NaN(),
			Confidence:     1.0,
		}); err == nil {
			t.Fatal("expected error for NaN SuggestedDelta")
		}
	})

	t.Run("MUST persist registered detectors and PENDING_APPROVAL proposals against migrations/0002_telemetry_schema.sql", func(t *testing.T) {
		db := openMigratedTestDB(t)
		store, err := detector.NewSQLiteCalibrationStore(db)
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()

		if err := store.RegisterDetector(ctx, "det_path", detector.SemiringTropicalMinPlus, nil); err != nil {
			t.Fatalf("RegisterDetector: %v", err)
		}
		if err := store.RegisterDetector(ctx, "det_eq", detector.SemiringEquilibriumLinearSchur, nil); err != nil {
			t.Fatalf("RegisterDetector(equilibrium_linear_schur): %v", err)
		}
		optID, err := store.RecordProposal(ctx, detector.CalibrationProposal{
			DetectorID:     "det_path",
			WindowID:       "w2",
			TargetKnob:     "route:ingress->egress",
			SuggestedDelta: 15.5,
			Confidence:     1.0,
		})
		if err != nil || optID <= 0 {
			t.Fatalf("RecordProposal = (%d, %v), want (>0, nil)", optID, err)
		}

		pending, err := store.ListPendingProposals(ctx, "det_path")
		if err != nil {
			t.Fatalf("ListPendingProposals: %v", err)
		}
		if len(pending) != 1 || pending[0].CalibrationStatus != "PENDING_APPROVAL" || pending[0].TargetKnob != "route:ingress->egress" {
			t.Fatalf("unexpected pending proposals: %+v", pending)
		}

		// Upsert existing detector, reject unregistered FK, and filter out non-PENDING rows.
		if err := store.RegisterDetector(ctx, "det_path", detector.SemiringMaxProduct, nil); err != nil {
			t.Fatalf("RegisterDetector upsert: %v", err)
		}
		if _, err := store.RecordProposal(ctx, detector.CalibrationProposal{
			DetectorID:     "unregistered_detector",
			TargetKnob:     "route:a->b",
			SuggestedDelta: 1.0,
			Confidence:     1.0,
		}); err == nil {
			t.Fatal("expected FK error for unregistered detector_id")
		}
		if _, err := db.ExecContext(ctx, `UPDATE suggested_optimizations SET calibration_status = 'APPROVED' WHERE opt_id = ?`, optID); err != nil {
			t.Fatalf("mark approved: %v", err)
		}
		afterApprove, err := store.ListPendingProposals(ctx, "det_path")
		if err != nil || len(afterApprove) != 0 {
			t.Fatalf("expected 0 pending proposals after approval, got (%+v, %v)", afterApprove, err)
		}
	})
}

func TestPathShiftDetector_Invariants(t *testing.T) {
	t.Run("MUST emit zero proposals whenever boundary path cost does not increase above RegressionThreshold", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			w12 := rapid.Float64Range(1.0, 50.0).Draw(t, "w12")
			w23 := rapid.Float64Range(1.0, 50.0).Draw(t, "w23")
			thresh := rapid.Float64Range(0.1, 20.0).Draw(t, "thresh")
			// Delta strictly below threshold (including negative improvements).
			delta := rapid.Float64Range(-math.Min(w12, 0.9), thresh*0.9).Draw(t, "delta")

			d, err := detector.NewPathShiftDetector(detector.PathShiftConfig{
				DetectorID:          "det_inv",
				Aggregation:         measurement.AggregateMean,
				RegressionThreshold: thresh,
				Hygiene:             detector.HygienePolicy{RequireCleanWindow: false},
			})
			if err != nil {
				t.Fatal(err)
			}

			win := measurement.WindowSpec{WindowID: "w", StreamID: "s", CapturingStates: graph.CapturingStates{1, 3}}
			baseBatch := adapter.NormalizedBatch{
				Window: win,
				Transitions: []measurement.TransitionEvent{
					{SourceNode: 1, TargetNode: 2, Weight: w12},
					{SourceNode: 2, TargetNode: 3, Weight: w23},
				},
			}
			if _, err := d.Evaluate(context.Background(), baseBatch); err != nil {
				t.Fatal(err)
			}

			nextBatch := adapter.NormalizedBatch{
				Window: win,
				Transitions: []measurement.TransitionEvent{
					{SourceNode: 1, TargetNode: 2, Weight: w12 + delta},
					{SourceNode: 2, TargetNode: 3, Weight: w23},
				},
			}
			props, err := d.Evaluate(context.Background(), nextBatch)
			if err != nil {
				t.Fatal(err)
			}
			if len(props) != 0 {
				t.Fatalf("delta=%v <= thresh=%v emitted unexpected proposals: %+v", delta, thresh, props)
			}
		})
	})
}

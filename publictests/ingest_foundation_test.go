package publictests

import (
	"context"
	"testing"

	"aquatic-genetic-target-evidence-vault/internal/curve"
	"aquatic-genetic-target-evidence-vault/internal/ingest"
)

func TestBatchAndArrivalOrderIndependence(t *testing.T) {
	a := ingest.NewMemoryMerger()
	b := ingest.NewMemoryMerger()
	r1 := reading("A1", 1, "10.000000")
	r2 := reading("A1", 2, "11.000000")
	if _, err := a.MergeBatch(context.Background(), []ingest.Reading{r1, r2}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.MergeBatch(context.Background(), []ingest.Reading{r2, r1}); err != nil {
		t.Fatal(err)
	}
	if len(a.Variants(context.Background())) != len(b.Variants(context.Background())) {
		t.Fatal("variant count changed with arrival order")
	}
}

func TestDuplicateAndConflictingReading(t *testing.T) {
	merger := ingest.NewMemoryMerger()
	r1 := reading("A1", 1, "10.000000")
	r2 := reading("A1", 1, "12.000000")
	stats, err := merger.MergeBatch(context.Background(), []ingest.Reading{r1, r1, r2})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Duplicate != 1 || stats.Conflicted != 1 {
		t.Fatalf("unexpected stats: %#v", stats)
	}
	for _, variant := range merger.Variants(context.Background()) {
		if variant.Status != ingest.VariantConflict {
			t.Fatalf("all variants for a conflicted key must be isolated: %#v", variant)
		}
	}
}

func TestUnknownWellPrecisionAndMissingCycle(t *testing.T) {
	boundary := ingest.Boundary{KnownWells: map[string]bool{"A1": true}, MaxCycle: 2, MaxSignal: curve.MustFixed("99.000000")}
	if _, code, err := ingest.Normalize(ingest.RawReading{Well: "Z9", Cycle: 1, Fluorescence: "1.000000"}, boundary); err == nil || code != "UNKNOWN_WELL" {
		t.Fatalf("expected unknown well, got %s %v", code, err)
	}
	if _, code, err := ingest.Normalize(ingest.RawReading{Well: "A1", Cycle: 1, Fluorescence: "1.0000001"}, boundary); err == nil || code != "BAD_PRECISION" {
		t.Fatalf("expected precision rejection, got %s %v", code, err)
	}
}

func reading(well string, cycle int, value string) ingest.Reading {
	r, _, err := ingest.Normalize(ingest.RawReading{RevisionID: "rev", InstrumentRun: "run", Well: well, Cycle: cycle, Channel: "FAM", Fluorescence: value}, ingest.Boundary{KnownWells: map[string]bool{well: true}, MaxCycle: 60, MaxSignal: curve.MustFixed("999.000000")})
	if err != nil {
		panic(err)
	}
	return r
}

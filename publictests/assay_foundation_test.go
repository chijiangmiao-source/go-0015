package publictests

import (
	"context"
	"testing"

	"aquatic-genetic-target-evidence-vault/internal/assay"
	"aquatic-genetic-target-evidence-vault/internal/curve"
	"aquatic-genetic-target-evidence-vault/internal/workflow"
)

func validRevision() assay.Revision {
	return assay.Revision{
		ID: "rev-public", Target: "target-a", Status: assay.StatusDraft, Version: 1, AlgorithmVersion: curve.AlgorithmVersion,
		Samples: []assay.Sample{{ID: "s1", CollectionID: "water-1", ExtractionBatch: "ext-1", InhibitionReference: curve.MustFixed("20.000000")}},
		Criteria: assay.Criteria{
			BaselineStart: 1, BaselineEnd: 2, FluorescenceThreshold: curve.MustFixed("5.000000"), ConfirmCycles: 2, MaxCycle: 5,
			CutoffCycle: curve.MustFixed("35.000000"), PositiveCqMin: curve.MustFixed("15.000000"), PositiveCqMax: curve.MustFixed("25.000000"),
			InhibitionMaxDelta: curve.MustFixed("2.000000"), MaxDetectionCq: curve.MustFixed("35.000000"), DetectionMinReplicates: 2,
			StandardSlopeMin: curve.MustFixed("2.000000"), StandardSlopeMax: curve.MustFixed("4.000000"), StandardR2Min: curve.MustFixed("0.990000"),
		},
		Wells: []assay.WellAssignment{
			{Well: "A1", SampleID: "s1", Role: assay.RoleSampleTarget, Channel: "FAM", PrimerLot: "p1"},
			{Well: "A2", SampleID: "s1", Role: assay.RoleSampleTarget, Channel: "FAM", PrimerLot: "p1"},
			{Well: "A3", SampleID: "s1", Role: assay.RoleSampleTarget, Channel: "FAM", PrimerLot: "p1"},
			{Well: "A4", SampleID: "s1", Role: assay.RoleSampleInhibition, Channel: "FAM", PrimerLot: "p1"},
			{Well: "B1", Role: assay.RoleExtractionBlank, Channel: "FAM", PrimerLot: "p1"},
			{Well: "B2", Role: assay.RoleNoTemplateBlank, Channel: "FAM", PrimerLot: "p1"},
			{Well: "B3", Role: assay.RolePositiveControl, Channel: "FAM", PrimerLot: "p1"},
			{Well: "C1", Role: assay.RoleStandard, ConcentrationLevel: 1, Channel: "FAM", PrimerLot: "p1"},
			{Well: "C2", Role: assay.RoleStandard, ConcentrationLevel: 1, Channel: "FAM", PrimerLot: "p1"},
			{Well: "C3", Role: assay.RoleStandard, ConcentrationLevel: 2, Channel: "FAM", PrimerLot: "p1"},
			{Well: "C4", Role: assay.RoleStandard, ConcentrationLevel: 2, Channel: "FAM", PrimerLot: "p1"},
			{Well: "D1", Role: assay.RoleStandard, ConcentrationLevel: 3, Channel: "FAM", PrimerLot: "p1"},
			{Well: "D2", Role: assay.RoleStandard, ConcentrationLevel: 3, Channel: "FAM", PrimerLot: "p1"},
			{Well: "D3", Role: assay.RoleStandard, ConcentrationLevel: 4, Channel: "FAM", PrimerLot: "p1"},
			{Well: "D4", Role: assay.RoleStandard, ConcentrationLevel: 4, Channel: "FAM", PrimerLot: "p1"},
		},
	}
}

func TestFreezeProducesImmutableHashAndVersion(t *testing.T) {
	store := assay.NewMemoryStore()
	service := assay.NewService(store)
	created, err := service.Create(context.Background(), validRevision())
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := service.Freeze(context.Background(), created.ID, created.Version)
	if err != nil {
		t.Fatal(err)
	}
	if frozen.Status != assay.StatusFrozen || frozen.PlanHash == "" || frozen.Version != 2 {
		t.Fatalf("unexpected frozen revision: %#v", frozen)
	}
}

func TestOverlappingWellIsRejected(t *testing.T) {
	rev := validRevision()
	rev.Wells[1].Well = rev.Wells[0].Well
	if err := assay.ValidateDraft(rev); err == nil {
		t.Fatal("expected overlapping well validation error")
	}
}

func TestTerminalStatesDoNotTransition(t *testing.T) {
	if workflow.CanTransition(assay.StatusCompleted, assay.StatusCancelled) {
		t.Fatal("completed revisions must be terminal")
	}
}

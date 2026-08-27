package publictests

import (
	"context"
	"testing"
	"time"

	"aquatic-genetic-target-evidence-vault/internal/adjudicate"
	"aquatic-genetic-target-evidence-vault/internal/assay"
	"aquatic-genetic-target-evidence-vault/internal/evidence"
)

func TestEvidenceArchiveIsDeterministic(t *testing.T) {
	at := time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC)
	a, err := evidence.BuildArchive(validRevision(), nil, nil, adjudicate.GlobalQuality{Passed: true}, nil, []string{"b", "a"}, at)
	if err != nil {
		t.Fatal(err)
	}
	b, err := evidence.BuildArchive(validRevision(), nil, nil, adjudicate.GlobalQuality{Passed: true}, nil, []string{"a", "b"}, at)
	if err != nil {
		t.Fatal(err)
	}
	if a.SHA256 != b.SHA256 {
		t.Fatalf("expected stable hash: %s != %s", a.SHA256, b.SHA256)
	}
}

func TestReplayProducesIdenticalEvidence(t *testing.T) {
	repo := evidence.NewMemoryRepository()
	archive, err := evidence.BuildArchive(validRevision(), nil, nil, adjudicate.GlobalQuality{Passed: true}, nil, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Seal(context.Background(), archive); err != nil {
		t.Fatal(err)
	}
	result, err := evidence.Replay(context.Background(), repo, archive)
	if err != nil || !result.Matched {
		t.Fatalf("expected matching replay: %#v %v", result, err)
	}
}

func TestSealIsIdempotentForSameHash(t *testing.T) {
	repo := evidence.NewMemoryRepository()
	archive := evidence.Archive{RevisionID: "rev", SHA256: "abc", Length: 3}
	if err := repo.Seal(context.Background(), archive); err != nil {
		t.Fatal(err)
	}
	if err := repo.Seal(context.Background(), archive); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetArchive(context.Background(), assay.Revision{ID: "rev"}.ID); err != nil {
		t.Fatal(err)
	}
}

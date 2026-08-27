package publictests

import (
	"context"
	"testing"
	"time"

	"aquatic-genetic-target-evidence-vault/internal/workflow"
)

func TestSingleActiveAnalysisAndStaleVersion(t *testing.T) {
	manager := workflow.NewJobManager()
	now := time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC)
	first, err := manager.Analyze(context.Background(), "rev", 2, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.Analyze(context.Background(), "rev", 2, now)
	if err != nil || second.ID != first.ID {
		t.Fatalf("expected idempotent active job: %#v %v", second, err)
	}
	if _, err := manager.Analyze(context.Background(), "rev", 3, now); err == nil {
		t.Fatal("expected stale version conflict")
	}
}

func TestExpiredLeaseRecoveryMatchesCleanRun(t *testing.T) {
	now := time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC)
	job := workflow.Job{RevisionID: "rev", Status: workflow.JobRunning, Attempt: 1, LeaseUntil: now.Add(-time.Second), Deadline: now.Add(time.Hour)}
	recovered := workflow.RecoverExpired(job, now, workflow.RecoveryPolicy{MaxAttempts: 3, Lease: time.Minute})
	if recovered.Status != workflow.JobQueued || recovered.Attempt != 2 {
		t.Fatalf("expected requeue: %#v", recovered)
	}
}

func TestWorkerPoolCapacityIsBounded(t *testing.T) {
	pool := workflow.NewWorkerPool(2)
	if pool.Capacity() != 2 {
		t.Fatalf("unexpected capacity %d", pool.Capacity())
	}
	status, err := pool.Run(context.Background(), workflow.Job{}, func(context.Context, workflow.Job) (workflow.JobStatus, error) {
		return workflow.JobCompleted, nil
	})
	if err != nil || status != workflow.JobCompleted {
		t.Fatalf("unexpected worker result %s %v", status, err)
	}
}

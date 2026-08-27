package workflow

import (
	"context"
	"errors"
	"sync"
	"time"
)

type JobStatus string

const (
	JobQueued    JobStatus = "QUEUED"
	JobRunning   JobStatus = "RUNNING"
	JobCompleted JobStatus = "COMPLETED"
	JobCancelled JobStatus = "CANCELLED"
	JobFailed    JobStatus = "FAILED"
)

type Job struct {
	ID         string    `json:"id"`
	RevisionID string    `json:"revision_id"`
	Version    int       `json:"version"`
	Status     JobStatus `json:"status"`
	Progress   int       `json:"progress"`
	Attempt    int       `json:"attempt"`
	LeaseUntil time.Time `json:"lease_until"`
	Deadline   time.Time `json:"deadline"`
}

var (
	ErrActiveJob       = errors.New("ACTIVE_JOB_EXISTS")
	ErrJobVersionStale = errors.New("VERSION_CONFLICT")
)

type JobManager struct {
	mu   sync.Mutex
	jobs map[string]Job
	next int
}

func NewJobManager() *JobManager {
	return &JobManager{jobs: map[string]Job{}, next: 1}
}

func (m *JobManager) Analyze(_ context.Context, revisionID string, version int, now time.Time) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.jobs[revisionID]; ok && (existing.Status == JobQueued || existing.Status == JobRunning) {
		if existing.Version != version {
			return Job{}, ErrJobVersionStale
		}
		return existing, nil
	}
	job := Job{
		ID: "job-" + revisionID, RevisionID: revisionID, Version: version, Status: JobQueued,
		Progress: 0, Attempt: 1, LeaseUntil: now.Add(time.Minute), Deadline: now.Add(10 * time.Minute),
	}
	m.jobs[revisionID] = job
	m.next++
	return job, nil
}

func (m *JobManager) Get(_ context.Context, revisionID string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[revisionID]
	return job, ok
}

func (m *JobManager) Save(job Job) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs[job.RevisionID] = job
}

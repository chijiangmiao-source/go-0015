package workflow

import "time"

type RecoveryPolicy struct {
	MaxAttempts int
	Lease       time.Duration
}

func RecoverExpired(job Job, now time.Time, policy RecoveryPolicy) Job {
	if job.Status != JobRunning || job.LeaseUntil.After(now) {
		return job
	}
	if policy.MaxAttempts < 1 {
		policy.MaxAttempts = 1
	}
	if job.Attempt >= policy.MaxAttempts || now.After(job.Deadline) {
		job.Status = JobCancelled
		job.Progress = 0
		return job
	}
	if policy.Lease <= 0 {
		policy.Lease = time.Minute
	}
	job.Status = JobQueued
	job.Attempt++
	job.LeaseUntil = now.Add(policy.Lease)
	return job
}

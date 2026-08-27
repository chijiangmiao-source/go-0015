package workflow

import "context"

type Analyzer func(context.Context, Job) (JobStatus, error)

type WorkerPool struct {
	capacity int
	sem      chan struct{}
}

func NewWorkerPool(capacity int) *WorkerPool {
	if capacity < 1 {
		capacity = 1
	}
	return &WorkerPool{capacity: capacity, sem: make(chan struct{}, capacity)}
}

func (p *WorkerPool) Capacity() int {
	return p.capacity
}

func (p *WorkerPool) Run(ctx context.Context, job Job, analyze Analyzer) (JobStatus, error) {
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	case <-ctx.Done():
		return JobCancelled, ctx.Err()
	}
	return analyze(ctx, job)
}

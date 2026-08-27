package assay

import (
	"context"
	"errors"
	"sync"

	"aquatic-genetic-target-evidence-vault/internal/curve"
)

var ErrVersionConflict = errors.New("VERSION_CONFLICT")

type Store interface {
	CreateRevision(ctx context.Context, revision Revision) (Revision, error)
	GetRevision(ctx context.Context, id string) (Revision, error)
	SaveRevision(ctx context.Context, revision Revision) error
}

type MemoryStore struct {
	mu        sync.Mutex
	revisions map[string]Revision
	next      int
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{revisions: map[string]Revision{}, next: 1}
}

func (s *MemoryStore) CreateRevision(_ context.Context, r Revision) (Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.ID == "" {
		r.ID = "rev-" + curve.Fixed(int64(s.next)).String()
		s.next++
	}
	if r.Status == "" {
		r.Status = StatusDraft
	}
	if r.Version == 0 {
		r.Version = 1
	}
	s.revisions[r.ID] = r
	return r, nil
}

func (s *MemoryStore) GetRevision(_ context.Context, id string) (Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.revisions[id]
	if !ok {
		return Revision{}, errors.New("NOT_FOUND")
	}
	return r, nil
}

func (s *MemoryStore) SaveRevision(_ context.Context, r Revision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revisions[r.ID] = r
	return nil
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Create(ctx context.Context, r Revision) (Revision, error) {
	return s.store.CreateRevision(ctx, r)
}

func (s *Service) Get(ctx context.Context, id string) (Revision, error) {
	return s.store.GetRevision(ctx, id)
}

func (s *Service) Freeze(ctx context.Context, id string, expectedVersion int) (Revision, error) {
	r, err := s.store.GetRevision(ctx, id)
	if err != nil {
		return Revision{}, err
	}
	if r.Version != expectedVersion {
		return Revision{}, ErrVersionConflict
	}
	if err := ValidateDraft(r); err != nil {
		return Revision{}, err
	}
	hash, err := r.FrozenHash()
	if err != nil {
		return Revision{}, err
	}
	r.Status = StatusFrozen
	r.PlanHash = hash
	r.Version++
	if err := s.store.SaveRevision(ctx, r); err != nil {
		return Revision{}, err
	}
	return r, nil
}

func (s *Service) UpdateDraft(ctx context.Context, id string, expectedVersion int, draft Revision) (Revision, error) {
	current, err := s.store.GetRevision(ctx, id)
	if err != nil {
		return Revision{}, err
	}
	if current.Version != expectedVersion {
		return Revision{}, ErrVersionConflict
	}
	if current.Status != StatusDraft {
		return Revision{}, errors.New("ILLEGAL_TRANSITION")
	}
	draft.ID = current.ID
	draft.Status = StatusDraft
	draft.Version = current.Version + 1
	if draft.AlgorithmVersion == "" {
		draft.AlgorithmVersion = curve.AlgorithmVersion
	}
	if err := s.store.SaveRevision(ctx, draft); err != nil {
		return Revision{}, err
	}
	return draft, nil
}

func (s *Service) StartIngest(ctx context.Context, id string, expectedVersion int) (Revision, error) {
	return s.transition(ctx, id, expectedVersion, StatusFrozen, StatusIngesting)
}

func (s *Service) FinishIngest(ctx context.Context, id string, expectedVersion int) (Revision, error) {
	return s.transition(ctx, id, expectedVersion, StatusIngesting, StatusReady)
}

func (s *Service) MarkAnalyzing(ctx context.Context, id string, expectedVersion int) (Revision, error) {
	return s.transition(ctx, id, expectedVersion, StatusReady, StatusAnalyzing)
}

func (s *Service) Complete(ctx context.Context, id string, expectedVersion int, status RevisionStatus) (Revision, error) {
	if status != StatusCompleted && status != StatusInvalidated {
		return Revision{}, errors.New("ILLEGAL_TERMINAL_STATUS")
	}
	current, err := s.store.GetRevision(ctx, id)
	if err != nil {
		return Revision{}, err
	}
	if current.Version != expectedVersion {
		return Revision{}, ErrVersionConflict
	}
	if current.Status != StatusAnalyzing {
		return Revision{}, errors.New("ILLEGAL_TRANSITION")
	}
	current.Status = status
	current.Version++
	if err := s.store.SaveRevision(ctx, current); err != nil {
		return Revision{}, err
	}
	return current, nil
}

func (s *Service) Cancel(ctx context.Context, id string, expectedVersion int) (Revision, error) {
	current, err := s.store.GetRevision(ctx, id)
	if err != nil {
		return Revision{}, err
	}
	if current.Version != expectedVersion {
		return Revision{}, ErrVersionConflict
	}
	if IsTerminal(current.Status) {
		return Revision{}, errors.New("ILLEGAL_TRANSITION")
	}
	current.Status = StatusCancelled
	current.Version++
	if err := s.store.SaveRevision(ctx, current); err != nil {
		return Revision{}, err
	}
	return current, nil
}

func (s *Service) transition(ctx context.Context, id string, expectedVersion int, from, to RevisionStatus) (Revision, error) {
	current, err := s.store.GetRevision(ctx, id)
	if err != nil {
		return Revision{}, err
	}
	if current.Version != expectedVersion {
		return Revision{}, ErrVersionConflict
	}
	if current.Status != from {
		return Revision{}, errors.New("ILLEGAL_TRANSITION")
	}
	current.Status = to
	current.Version++
	if err := s.store.SaveRevision(ctx, current); err != nil {
		return Revision{}, err
	}
	return current, nil
}

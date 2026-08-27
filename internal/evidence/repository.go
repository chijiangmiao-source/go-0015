package evidence

import (
	"context"
	"errors"
	"sync"
)

type Archive struct {
	RevisionID      string `json:"revision_id"`
	ManifestVersion string `json:"manifest_version"`
	Blob            []byte `json:"blob"`
	SHA256          string `json:"sha256"`
	Length          int    `json:"length"`
	CreatedAt       string `json:"created_at"`
}

type Repository interface {
	Seal(ctx context.Context, archive Archive) error
	GetArchive(ctx context.Context, revisionID string) (Archive, error)
}

type MemoryRepository struct {
	mu       sync.Mutex
	archives map[string]Archive
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{archives: map[string]Archive{}}
}

func (r *MemoryRepository) Seal(_ context.Context, archive Archive) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.archives[archive.RevisionID]; ok {
		if existing.SHA256 == archive.SHA256 {
			return nil
		}
		return errors.New("EVIDENCE_HASH_CONFLICT")
	}
	r.archives[archive.RevisionID] = archive
	return nil
}

func (r *MemoryRepository) GetArchive(_ context.Context, revisionID string) (Archive, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	archive, ok := r.archives[revisionID]
	if !ok {
		return Archive{}, errors.New("NOT_FOUND")
	}
	return archive, nil
}

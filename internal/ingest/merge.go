package ingest

import (
	"context"
	"sync"
)

type Merger interface {
	MergeBatch(ctx context.Context, readings []Reading) (BatchStats, error)
	Variants(ctx context.Context) []Variant
}

type MemoryMerger struct {
	mu       sync.Mutex
	variants map[ReadingKey][]Variant
}

func NewMemoryMerger() *MemoryMerger {
	return &MemoryMerger{variants: map[ReadingKey][]Variant{}}
}

func (m *MemoryMerger) MergeBatch(_ context.Context, readings []Reading) (BatchStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stats := BatchStats{}
	for _, r := range readings {
		existing := m.variants[r.Key]
		if len(existing) == 0 {
			m.variants[r.Key] = []Variant{{Reading: r, Status: VariantAccepted, DuplicateCount: 1}}
			stats.Accepted++
			stats.Items = append(stats.Items, ItemResult{Key: r.Key, Status: string(VariantAccepted), Code: "ACCEPTED"})
			continue
		}
		matched := -1
		for i := range existing {
			if existing[i].Reading.PayloadHash == r.PayloadHash {
				matched = i
				break
			}
		}
		if matched >= 0 {
			existing[matched].DuplicateCount++
			m.variants[r.Key] = existing
			stats.Duplicate++
			stats.Items = append(stats.Items, ItemResult{Key: r.Key, Status: string(existing[matched].Status), Code: "DUPLICATE"})
			continue
		}
		for i := range existing {
			existing[i].Status = VariantConflict
			existing[i].Code = "CONFLICT"
		}
		existing = append(existing, Variant{Reading: r, Status: VariantConflict, DuplicateCount: 1, Code: "CONFLICT"})
		m.variants[r.Key] = existing
		stats.Conflicted++
		stats.Items = append(stats.Items, ItemResult{Key: r.Key, Status: string(VariantConflict), Code: "CONFLICT"})
	}
	return stats, nil
}

func (m *MemoryMerger) Variants(_ context.Context) []Variant {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Variant
	for _, variants := range m.variants {
		out = append(out, variants...)
	}
	return out
}

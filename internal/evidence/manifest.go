package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	"aquatic-genetic-target-evidence-vault/internal/adjudicate"
	"aquatic-genetic-target-evidence-vault/internal/assay"
	"aquatic-genetic-target-evidence-vault/internal/curve"
	"aquatic-genetic-target-evidence-vault/internal/ingest"
)

const ManifestVersion = "evidence-manifest-v1"

type Manifest struct {
	ManifestVersion string                   `json:"manifest_version"`
	Revision        assay.Revision           `json:"revision"`
	Readings        []ingest.Variant         `json:"readings"`
	Curves          []curve.Result           `json:"curves"`
	Quality         adjudicate.GlobalQuality `json:"quality"`
	Calls           []adjudicate.SampleCall  `json:"calls"`
	Events          []string                 `json:"events"`
}

func BuildArchive(revision assay.Revision, readings []ingest.Variant, curves []curve.Result, quality adjudicate.GlobalQuality, calls []adjudicate.SampleCall, events []string, at time.Time) (Archive, error) {
	manifest := Manifest{ManifestVersion: ManifestVersion, Revision: revision, Readings: readings, Curves: curves, Quality: quality, Calls: calls, Events: events}
	normalizeManifest(&manifest)
	blob, err := json.Marshal(manifest)
	if err != nil {
		return Archive{}, err
	}
	sum := sha256.Sum256(blob)
	return Archive{
		RevisionID: revision.ID, ManifestVersion: ManifestVersion, Blob: blob,
		SHA256: hex.EncodeToString(sum[:]), Length: len(blob), CreatedAt: at.UTC().Format(time.RFC3339Nano),
	}, nil
}

func normalizeManifest(m *Manifest) {
	sort.Slice(m.Readings, func(i, j int) bool {
		a, b := m.Readings[i].Reading.Key, m.Readings[j].Reading.Key
		if a.RevisionID != b.RevisionID {
			return a.RevisionID < b.RevisionID
		}
		if a.InstrumentRun != b.InstrumentRun {
			return a.InstrumentRun < b.InstrumentRun
		}
		if a.Well != b.Well {
			return a.Well < b.Well
		}
		if a.Cycle != b.Cycle {
			return a.Cycle < b.Cycle
		}
		return a.Channel < b.Channel
	})
	sort.Slice(m.Curves, func(i, j int) bool { return m.Curves[i].Well < m.Curves[j].Well })
	sort.Slice(m.Calls, func(i, j int) bool { return m.Calls[i].SampleID < m.Calls[j].SampleID })
	sort.Strings(m.Events)
}

package assay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"aquatic-genetic-target-evidence-vault/internal/curve"
)

type RevisionStatus string

const (
	StatusDraft       RevisionStatus = "DRAFT"
	StatusFrozen      RevisionStatus = "FROZEN"
	StatusIngesting   RevisionStatus = "INGESTING"
	StatusReady       RevisionStatus = "READY"
	StatusAnalyzing   RevisionStatus = "ANALYZING"
	StatusCompleted   RevisionStatus = "COMPLETED"
	StatusInvalidated RevisionStatus = "INVALIDATED"
	StatusCancelled   RevisionStatus = "CANCELLED"
	StatusSuperseded  RevisionStatus = "SUPERSEDED"
)

type WellRole string

const (
	RoleSampleTarget     WellRole = "SAMPLE_TARGET"
	RoleSampleInhibition WellRole = "SAMPLE_INHIBITION"
	RoleExtractionBlank  WellRole = "EXTRACTION_BLANK"
	RoleNoTemplateBlank  WellRole = "NO_TEMPLATE_BLANK"
	RolePositiveControl  WellRole = "POSITIVE_CONTROL"
	RoleStandard         WellRole = "STANDARD"
)

type Sample struct {
	ID                  string      `json:"id"`
	CollectionID        string      `json:"collection_id"`
	ExtractionBatch     string      `json:"extraction_batch"`
	InhibitionReference curve.Fixed `json:"inhibition_reference"`
}

type WellAssignment struct {
	Well               string   `json:"well"`
	SampleID           string   `json:"sample_id,omitempty"`
	Role               WellRole `json:"role"`
	ConcentrationLevel int      `json:"concentration_level,omitempty"`
	Channel            string   `json:"channel"`
	PrimerLot          string   `json:"primer_lot"`
}

type Criteria struct {
	BaselineStart          int         `json:"baseline_start"`
	BaselineEnd            int         `json:"baseline_end"`
	FluorescenceThreshold  curve.Fixed `json:"fluorescence_threshold"`
	ConfirmCycles          int         `json:"confirm_cycles"`
	MaxCycle               int         `json:"max_cycle"`
	CutoffCycle            curve.Fixed `json:"cutoff_cycle"`
	PositiveCqMin          curve.Fixed `json:"positive_cq_min"`
	PositiveCqMax          curve.Fixed `json:"positive_cq_max"`
	InhibitionMaxDelta     curve.Fixed `json:"inhibition_max_delta"`
	MaxDetectionCq         curve.Fixed `json:"max_detection_cq"`
	DetectionMinReplicates int         `json:"detection_min_replicates"`
	StandardSlopeMin       curve.Fixed `json:"standard_slope_min"`
	StandardSlopeMax       curve.Fixed `json:"standard_slope_max"`
	StandardR2Min          curve.Fixed `json:"standard_r2_min"`
}

type Revision struct {
	ID               string           `json:"id"`
	Target           string           `json:"target"`
	Status           RevisionStatus   `json:"status"`
	Version          int              `json:"version"`
	Samples          []Sample         `json:"samples"`
	Wells            []WellAssignment `json:"wells"`
	Criteria         Criteria         `json:"criteria"`
	AlgorithmVersion string           `json:"algorithm_version"`
	PlanHash         string           `json:"plan_hash"`
}

func (r Revision) FrozenHash() (string, error) {
	copy := r
	copy.PlanHash = ""
	copy.Status = StatusFrozen
	sort.Slice(copy.Samples, func(i, j int) bool { return copy.Samples[i].ID < copy.Samples[j].ID })
	sort.Slice(copy.Wells, func(i, j int) bool { return copy.Wells[i].Well < copy.Wells[j].Well })
	data, err := json.Marshal(copy)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (r Revision) WellSet() map[string]WellAssignment {
	out := make(map[string]WellAssignment, len(r.Wells))
	for _, w := range r.Wells {
		out[w.Well] = w
	}
	return out
}

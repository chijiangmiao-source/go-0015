package workflow

import "aquatic-genetic-target-evidence-vault/internal/assay"

func CanTransition(from, to assay.RevisionStatus) bool {
	if assay.IsTerminal(from) {
		return false
	}
	switch from {
	case assay.StatusDraft:
		return to == assay.StatusFrozen || to == assay.StatusCancelled
	case assay.StatusFrozen:
		return to == assay.StatusIngesting || to == assay.StatusCancelled
	case assay.StatusIngesting:
		return to == assay.StatusReady || to == assay.StatusCancelled
	case assay.StatusReady:
		return to == assay.StatusAnalyzing || to == assay.StatusCancelled
	case assay.StatusAnalyzing:
		return to == assay.StatusCompleted || to == assay.StatusInvalidated || to == assay.StatusCancelled
	default:
		return false
	}
}

type StateEvent struct {
	RevisionID string               `json:"revision_id"`
	Sequence   int                  `json:"sequence"`
	From       assay.RevisionStatus `json:"from"`
	To         assay.RevisionStatus `json:"to"`
	Version    int                  `json:"version"`
	Reason     string               `json:"reason"`
}

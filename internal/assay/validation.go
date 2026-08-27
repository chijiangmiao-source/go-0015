package assay

import "fmt"

type ValidationError struct {
	Code    string
	Message string
}

func (e ValidationError) Error() string {
	return e.Code + ": " + e.Message
}

func ValidateDraft(r Revision) error {
	if r.Target == "" {
		return ValidationError{Code: "TARGET_REQUIRED", Message: "target is required"}
	}
	if r.Criteria.MaxCycle < 1 {
		return ValidationError{Code: "MAX_CYCLE_REQUIRED", Message: "max cycle must be positive"}
	}
	seen := map[string]bool{}
	for _, w := range r.Wells {
		if w.Well == "" || w.Role == "" || w.Channel == "" || w.PrimerLot == "" {
			return ValidationError{Code: "WELL_INCOMPLETE", Message: "well, role, channel, and primer lot are required"}
		}
		if seen[w.Well] {
			return ValidationError{Code: "WELL_OVERLAP", Message: fmt.Sprintf("well %s has multiple roles", w.Well)}
		}
		seen[w.Well] = true
	}
	samples := map[string]Sample{}
	targetCounts := map[string]int{}
	inhibitionCounts := map[string]int{}
	for _, s := range r.Samples {
		samples[s.ID] = s
	}
	extractionBlank, ntc, positive := 0, 0, 0
	standardByLevel := map[int]int{}
	for _, w := range r.Wells {
		switch w.Role {
		case RoleSampleTarget:
			if _, ok := samples[w.SampleID]; !ok {
				return ValidationError{Code: "UNKNOWN_SAMPLE", Message: w.SampleID}
			}
			targetCounts[w.SampleID]++
		case RoleSampleInhibition:
			if _, ok := samples[w.SampleID]; !ok {
				return ValidationError{Code: "UNKNOWN_SAMPLE", Message: w.SampleID}
			}
			inhibitionCounts[w.SampleID]++
		case RoleExtractionBlank:
			extractionBlank++
		case RoleNoTemplateBlank:
			ntc++
		case RolePositiveControl:
			positive++
		case RoleStandard:
			if w.ConcentrationLevel < 1 {
				return ValidationError{Code: "STANDARD_LEVEL_REQUIRED", Message: w.Well}
			}
			standardByLevel[w.ConcentrationLevel]++
		default:
			return ValidationError{Code: "UNKNOWN_ROLE", Message: string(w.Role)}
		}
	}
	for _, s := range r.Samples {
		if targetCounts[s.ID] != 3 {
			return ValidationError{Code: "TARGET_REPLICATES_REQUIRED", Message: s.ID}
		}
		if inhibitionCounts[s.ID] != 1 {
			return ValidationError{Code: "INHIBITION_REQUIRED", Message: s.ID}
		}
	}
	if extractionBlank < 1 || ntc < 1 || positive < 1 {
		return ValidationError{Code: "CONTROL_REQUIRED", Message: "blank and positive controls are required"}
	}
	if len(standardByLevel) < 4 {
		return ValidationError{Code: "STANDARD_LEVELS_REQUIRED", Message: "at least four standard levels are required"}
	}
	for level, count := range standardByLevel {
		if count < 2 {
			return ValidationError{Code: "STANDARD_REPLICATES_REQUIRED", Message: fmt.Sprint(level)}
		}
	}
	return nil
}

func IsTerminal(status RevisionStatus) bool {
	switch status {
	case StatusCompleted, StatusInvalidated, StatusCancelled, StatusSuperseded:
		return true
	default:
		return false
	}
}

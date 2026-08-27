package adjudicate

import "aquatic-genetic-target-evidence-vault/internal/curve"

type ControlInputs struct {
	BlankCurves    []curve.Result
	PositiveCurves []curve.Result
	CutoffCycle    curve.Fixed
	PositiveMin    curve.Fixed
	PositiveMax    curve.Fixed
	Standard       StandardCurveResult
}

type GlobalQuality struct {
	Passed  bool     `json:"passed"`
	Reasons []Reason `json:"reasons"`
}

func EvaluateGlobalControls(in ControlInputs) GlobalQuality {
	q := GlobalQuality{Passed: true}
	for _, blank := range in.BlankCurves {
		if blank.Valid && blank.Crossed && blank.ThresholdCycle < in.CutoffCycle {
			q.Passed = false
			q.Reasons = append(q.Reasons, NewReason(PriorityCriticalControl, "", blank.Well, blank.CrossingCycle, "BLANK_CONTAMINATION"))
		}
	}
	for _, positive := range in.PositiveCurves {
		if !positive.Valid || !positive.Crossed || positive.ThresholdCycle < in.PositiveMin || positive.ThresholdCycle > in.PositiveMax {
			q.Passed = false
			q.Reasons = append(q.Reasons, NewReason(PriorityCriticalControl, "", positive.Well, positive.CrossingCycle, "POSITIVE_CONTROL_FAILED"))
		}
	}
	if !in.Standard.Passed {
		q.Passed = false
		q.Reasons = append(q.Reasons, in.Standard.Reasons...)
	}
	SortReasons(q.Reasons)
	return q
}

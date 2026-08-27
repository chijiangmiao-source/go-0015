package adjudicate

import "aquatic-genetic-target-evidence-vault/internal/curve"

type SampleInput struct {
	SampleID               string
	TargetReplicates       []curve.Result
	Inhibition             curve.Result
	InhibitionReference    curve.Fixed
	InhibitionMaxDelta     curve.Fixed
	MaxDetectionCq         curve.Fixed
	DetectionMinReplicates int
}

type SampleOutcome string

const (
	OutcomeDetected     SampleOutcome = "DETECTED"
	OutcomeNotDetected  SampleOutcome = "NOT_DETECTED"
	OutcomeInconclusive SampleOutcome = "INCONCLUSIVE"
	OutcomeSuppressed   SampleOutcome = "SUPPRESSED"
)

type SampleCall struct {
	SampleID string        `json:"sample_id"`
	Outcome  SampleOutcome `json:"outcome"`
	Reasons  []Reason      `json:"reasons"`
}

func DecideSample(in SampleInput) SampleCall {
	call := SampleCall{SampleID: in.SampleID, Outcome: OutcomeInconclusive}
	inhibited := !in.Inhibition.Valid || !in.Inhibition.Crossed || in.Inhibition.ThresholdCycle-in.InhibitionReference > in.InhibitionMaxDelta
	if inhibited {
		call.Reasons = append(call.Reasons, NewReason(PrioritySampleInhibition, in.SampleID, in.Inhibition.Well, in.Inhibition.CrossingCycle, "SAMPLE_INHIBITION"))
	}
	positives := 0
	validTargets := 0
	for _, rep := range in.TargetReplicates {
		if !rep.Valid {
			call.Reasons = append(call.Reasons, NewReason(PriorityReadingIntegrity, in.SampleID, rep.Well, rep.CrossingCycle, "REPLICATE_INVALID"))
			continue
		}
		validTargets++
		if rep.Crossed && rep.ThresholdCycle <= in.MaxDetectionCq {
			positives++
		}
	}
	if inhibited {
		SortReasons(call.Reasons)
		return call
	}
	if positives >= in.DetectionMinReplicates {
		call.Outcome = OutcomeDetected
	} else if positives == 0 && validTargets == len(in.TargetReplicates) {
		call.Outcome = OutcomeNotDetected
	} else {
		call.Reasons = append(call.Reasons, NewReason(PriorityReplicateConsensus, in.SampleID, "", 0, "REPLICATE_CONSENSUS"))
	}
	SortReasons(call.Reasons)
	return call
}

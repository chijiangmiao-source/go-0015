package publictests

import (
	"testing"

	"aquatic-genetic-target-evidence-vault/internal/adjudicate"
	"aquatic-genetic-target-evidence-vault/internal/curve"
)

func TestStandardCurveRegressionBoundaries(t *testing.T) {
	result := adjudicate.Regress([]adjudicate.StandardPoint{
		{Level: 1, Cq: curve.MustFixed("12.000000")},
		{Level: 2, Cq: curve.MustFixed("14.000000")},
		{Level: 3, Cq: curve.MustFixed("16.000000")},
		{Level: 4, Cq: curve.MustFixed("18.000000")},
	}, curve.MustFixed("2.000000"), curve.MustFixed("2.000000"), curve.MustFixed("1.000000"))
	if !result.Passed {
		t.Fatalf("equal regression boundaries must pass: %#v", result)
	}
}

func TestPositiveControlClosedInterval(t *testing.T) {
	quality := adjudicate.EvaluateGlobalControls(adjudicate.ControlInputs{
		PositiveCurves: []curve.Result{{Well: "P1", Valid: true, Crossed: true, ThresholdCycle: curve.MustFixed("20.000000")}},
		PositiveMin:    curve.MustFixed("20.000000"), PositiveMax: curve.MustFixed("20.000000"),
		Standard: adjudicate.StandardCurveResult{Passed: true},
	})
	if !quality.Passed {
		t.Fatalf("closed interval positive control should pass: %#v", quality)
	}
}

func TestInhibitionAtLimitPasses(t *testing.T) {
	call := adjudicate.DecideSample(adjudicate.SampleInput{
		SampleID: "s1", Inhibition: curve.Result{Well: "I1", Valid: true, Crossed: true, ThresholdCycle: curve.MustFixed("22.000000")},
		InhibitionReference: curve.MustFixed("20.000000"), InhibitionMaxDelta: curve.MustFixed("2.000000"),
		MaxDetectionCq: curve.MustFixed("35.000000"), DetectionMinReplicates: 2,
		TargetReplicates: []curve.Result{{Valid: true}, {Valid: true}, {Valid: true}},
	})
	if call.Outcome != adjudicate.OutcomeNotDetected {
		t.Fatalf("inhibition equal to limit should pass: %#v", call)
	}
}

func TestStableMultipleReasonOrdering(t *testing.T) {
	reasons := []adjudicate.Reason{
		adjudicate.NewReason(adjudicate.PriorityReplicateConsensus, "s2", "A2", 2, "Z"),
		adjudicate.NewReason(adjudicate.PriorityReadingIntegrity, "s1", "A1", 1, "A"),
	}
	adjudicate.SortReasons(reasons)
	if reasons[0].Priority != adjudicate.PriorityReadingIntegrity {
		t.Fatalf("reasons not sorted by priority: %#v", reasons)
	}
}

package publictests

import (
	"testing"

	"aquatic-genetic-target-evidence-vault/internal/curve"
)

func TestBaselineMedianAndCrossingInterpolation(t *testing.T) {
	q := quantifier()
	res := q.QuantifyWell("A1", points("10.000000", "10.000000", "12.000000", "16.000000", "16.000000"))
	if !res.Valid || !res.Crossed {
		t.Fatalf("expected crossing: %#v", res)
	}
	if res.Baseline != curve.MustFixed("10.000000") || res.ThresholdCycle != curve.MustFixed("3.750000") {
		t.Fatalf("unexpected baseline or Cq: %#v", res)
	}
}

func TestExactThresholdCountsAsCrossing(t *testing.T) {
	q := quantifier()
	res := q.QuantifyWell("A1", points("0.000000", "0.000000", "5.000000", "5.000000", "5.000000"))
	if !res.Crossed || res.ThresholdCycle != curve.MustFixed("3.000000") {
		t.Fatalf("expected exact threshold crossing: %#v", res)
	}
}

func TestConsecutiveConfirmationRejectsSpike(t *testing.T) {
	q := quantifier()
	res := q.QuantifyWell("A1", points("0.000000", "0.000000", "6.000000", "1.000000", "6.000000"))
	if res.Crossed {
		t.Fatalf("single spike must not cross: %#v", res)
	}
}

func TestEarlyCrossingAndConflictedPointInvalid(t *testing.T) {
	q := quantifier()
	early := q.QuantifyWell("A1", points("0.000000", "20.000000", "20.000000", "20.000000", "20.000000"))
	if early.Valid || early.Reasons[0] != "EARLY_CROSSING" {
		t.Fatalf("expected early crossing invalidation: %#v", early)
	}
	conflicted := points("0.000000", "0.000000", "1.000000", "2.000000", "3.000000")
	conflicted[2].Status = curve.PointConflict
	res := q.QuantifyWell("A1", conflicted)
	if res.Valid || res.Reasons[0] != "CONFLICTED_POINT" {
		t.Fatalf("expected conflicted point invalidation: %#v", res)
	}
}

func quantifier() curve.Quantifier {
	return curve.Quantifier{BaselineStart: 1, BaselineEnd: 2, Threshold: curve.MustFixed("5.000000"), ConfirmCycles: 2, MaxCycle: 5}
}

func points(values ...string) []curve.Point {
	out := make([]curve.Point, len(values))
	for i, v := range values {
		out[i] = curve.Point{Cycle: i + 1, Fluorescence: curve.MustFixed(v), Status: curve.PointAccepted}
	}
	return out
}

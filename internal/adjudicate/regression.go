package adjudicate

import "aquatic-genetic-target-evidence-vault/internal/curve"

type StandardPoint struct {
	Level int
	Cq    curve.Fixed
}

type StandardCurveResult struct {
	Slope     curve.Fixed `json:"slope"`
	Intercept curve.Fixed `json:"intercept"`
	R2        curve.Fixed `json:"r2"`
	Passed    bool        `json:"passed"`
	Reasons   []Reason    `json:"reasons"`
}

func Regress(points []StandardPoint, slopeMin, slopeMax, r2Min curve.Fixed) StandardCurveResult {
	if len(points) < 4 {
		return StandardCurveResult{Reasons: []Reason{NewReason(PriorityCriticalControl, "", "", 0, "STANDARD_LEVELS_MISSING")}}
	}
	n := float64(len(points))
	var sx, sy, sxy, sx2, sy2 float64
	for _, p := range points {
		x := float64(p.Level)
		y := float64(p.Cq) / float64(curve.Scale)
		sx += x
		sy += y
		sxy += x * y
		sx2 += x * x
		sy2 += y * y
	}
	denom := n*sx2 - sx*sx
	if denom == 0 {
		return StandardCurveResult{Reasons: []Reason{NewReason(PriorityCriticalControl, "", "", 0, "STANDARD_REGRESSION_UNDEFINED")}}
	}
	slope := (n*sxy - sx*sy) / denom
	intercept := (sy - slope*sx) / n
	rDenom := (n*sx2 - sx*sx) * (n*sy2 - sy*sy)
	r2 := 1.0
	if rDenom > 0 {
		r := (n*sxy - sx*sy) / sqrt(rDenom)
		r2 = r * r
	}
	res := StandardCurveResult{Slope: fromFloat(slope), Intercept: fromFloat(intercept), R2: fromFloat(r2), Passed: true}
	if res.Slope < slopeMin || res.Slope > slopeMax {
		res.Passed = false
		res.Reasons = append(res.Reasons, NewReason(PriorityCriticalControl, "", "", 0, "STANDARD_SLOPE_FAILED"))
	}
	if res.R2 < r2Min {
		res.Passed = false
		res.Reasons = append(res.Reasons, NewReason(PriorityCriticalControl, "", "", 0, "STANDARD_R2_FAILED"))
	}
	return res
}

func fromFloat(v float64) curve.Fixed {
	if v >= 0 {
		return curve.Fixed(v*float64(curve.Scale) + 0.5)
	}
	return curve.Fixed(v*float64(curve.Scale) - 0.5)
}

func sqrt(v float64) float64 {
	z := v
	for i := 0; i < 12; i++ {
		z -= (z*z - v) / (2 * z)
	}
	return z
}

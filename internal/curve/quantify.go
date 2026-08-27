package curve

import "sort"

const AlgorithmVersion = "curve-quantifier-v1"

type PointStatus string

const (
	PointAccepted PointStatus = "ACCEPTED"
	PointConflict PointStatus = "CONFLICT"
	PointRejected PointStatus = "REJECTED"
)

type Point struct {
	Cycle        int         `json:"cycle"`
	Fluorescence Fixed       `json:"fluorescence"`
	Status       PointStatus `json:"status"`
}

type Quantifier struct {
	BaselineStart int
	BaselineEnd   int
	Threshold     Fixed
	ConfirmCycles int
	MaxCycle      int
}

type Result struct {
	Well             string   `json:"well"`
	Valid            bool     `json:"valid"`
	Baseline         Fixed    `json:"baseline"`
	ThresholdCycle   Fixed    `json:"threshold_cycle"`
	CrossingCycle    int      `json:"crossing_cycle"`
	Crossed          bool     `json:"crossed"`
	Reasons          []string `json:"reasons"`
	AlgorithmVersion string   `json:"algorithm_version"`
}

func (q Quantifier) QuantifyWell(well string, points []Point) Result {
	res := Result{Well: well, Valid: true, AlgorithmVersion: AlgorithmVersion}
	if q.MaxCycle < 1 || q.BaselineStart < 1 || q.BaselineEnd < q.BaselineStart {
		return invalid(res, "INVALID_CRITERIA")
	}
	ordered := append([]Point(nil), points...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Cycle < ordered[j].Cycle })
	if len(ordered) != q.MaxCycle {
		return invalid(res, "MISSING_CYCLE")
	}
	for i, p := range ordered {
		if p.Cycle != i+1 {
			return invalid(res, "MISSING_CYCLE")
		}
		if p.Status == PointConflict {
			return invalid(res, "CONFLICTED_POINT")
		}
		if p.Status != PointAccepted {
			return invalid(res, "REJECTED_POINT")
		}
	}
	baseline, ok := BaselineMedian(ordered, q.BaselineStart, q.BaselineEnd)
	if !ok {
		return invalid(res, "MISSING_BASELINE")
	}
	res.Baseline = baseline
	corrected := make([]Point, len(ordered))
	for i, p := range ordered {
		corrected[i] = p
		corrected[i].Fluorescence = p.Fluorescence - baseline
	}
	for _, p := range corrected[:q.BaselineEnd] {
		if p.Fluorescence >= q.Threshold {
			return invalid(res, "EARLY_CROSSING")
		}
	}
	cq, cycle, crossed := FindCrossing(corrected, q.Threshold, q.ConfirmCycles)
	res.Crossed = crossed
	res.CrossingCycle = cycle
	res.ThresholdCycle = cq
	return res
}

func invalid(res Result, reason string) Result {
	res.Valid = false
	res.Reasons = append(res.Reasons, reason)
	return res
}

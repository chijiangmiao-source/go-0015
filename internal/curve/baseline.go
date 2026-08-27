package curve

import "sort"

func BaselineMedian(points []Point, startCycle, endCycle int) (Fixed, bool) {
	var values []Fixed
	for _, p := range points {
		if p.Cycle >= startCycle && p.Cycle <= endCycle && p.Status == PointAccepted {
			values = append(values, p.Fluorescence)
		}
	}
	if len(values) == 0 {
		return 0, false
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid], true
	}
	return Mean([]Fixed{values[mid-1], values[mid]}), true
}

package curve

func FindCrossing(corrected []Point, threshold Fixed, confirmCycles int) (Fixed, int, bool) {
	if confirmCycles < 1 {
		confirmCycles = 1
	}
	for i := range corrected {
		if corrected[i].Status != PointAccepted || corrected[i].Fluorescence < threshold {
			continue
		}
		if i == 0 || corrected[i-1].Fluorescence >= threshold {
			continue
		}
		if i+confirmCycles > len(corrected) {
			return 0, 0, false
		}
		ok := true
		for j := 0; j < confirmCycles; j++ {
			if corrected[i+j].Status != PointAccepted || corrected[i+j].Fluorescence < threshold {
				ok = false
				break
			}
		}
		if ok {
			return InterpolateCycle(corrected[i-1].Cycle, corrected[i].Cycle, threshold, corrected[i-1].Fluorescence, corrected[i].Fluorescence), corrected[i].Cycle, true
		}
	}
	return 0, 0, false
}

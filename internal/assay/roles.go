package assay

import "sort"

type LayoutIndex struct {
	ByWell       map[string]WellAssignment
	Targets      map[string][]WellAssignment
	Inhibitions  map[string]WellAssignment
	Blanks       []WellAssignment
	Positives    []WellAssignment
	Standards    map[int][]WellAssignment
	SampleByID   map[string]Sample
	SampleOrder  []string
	KnownWellSet map[string]bool
}

func IndexLayout(r Revision) LayoutIndex {
	idx := LayoutIndex{
		ByWell:       map[string]WellAssignment{},
		Targets:      map[string][]WellAssignment{},
		Inhibitions:  map[string]WellAssignment{},
		Standards:    map[int][]WellAssignment{},
		SampleByID:   map[string]Sample{},
		KnownWellSet: map[string]bool{},
	}
	for _, sample := range r.Samples {
		idx.SampleByID[sample.ID] = sample
		idx.SampleOrder = append(idx.SampleOrder, sample.ID)
	}
	sort.Strings(idx.SampleOrder)
	for _, well := range r.Wells {
		idx.ByWell[well.Well] = well
		idx.KnownWellSet[well.Well] = true
		switch well.Role {
		case RoleSampleTarget:
			idx.Targets[well.SampleID] = append(idx.Targets[well.SampleID], well)
		case RoleSampleInhibition:
			idx.Inhibitions[well.SampleID] = well
		case RoleExtractionBlank, RoleNoTemplateBlank:
			idx.Blanks = append(idx.Blanks, well)
		case RolePositiveControl:
			idx.Positives = append(idx.Positives, well)
		case RoleStandard:
			idx.Standards[well.ConcentrationLevel] = append(idx.Standards[well.ConcentrationLevel], well)
		}
	}
	for sampleID := range idx.Targets {
		sort.Slice(idx.Targets[sampleID], func(i, j int) bool { return idx.Targets[sampleID][i].Well < idx.Targets[sampleID][j].Well })
	}
	sort.Slice(idx.Blanks, func(i, j int) bool { return idx.Blanks[i].Well < idx.Blanks[j].Well })
	sort.Slice(idx.Positives, func(i, j int) bool { return idx.Positives[i].Well < idx.Positives[j].Well })
	for level := range idx.Standards {
		sort.Slice(idx.Standards[level], func(i, j int) bool { return idx.Standards[level][i].Well < idx.Standards[level][j].Well })
	}
	return idx
}

func (i LayoutIndex) WellsForRoles(roles ...WellRole) []WellAssignment {
	allowed := map[WellRole]bool{}
	for _, role := range roles {
		allowed[role] = true
	}
	var wells []WellAssignment
	for _, well := range i.ByWell {
		if allowed[well.Role] {
			wells = append(wells, well)
		}
	}
	sort.Slice(wells, func(a, b int) bool { return wells[a].Well < wells[b].Well })
	return wells
}

func (i LayoutIndex) SampleIDs() []string {
	return append([]string(nil), i.SampleOrder...)
}

func (i LayoutIndex) KnownWells() map[string]bool {
	out := make(map[string]bool, len(i.KnownWellSet))
	for k, v := range i.KnownWellSet {
		out[k] = v
	}
	return out
}

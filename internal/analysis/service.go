package analysis

import (
	"context"
	"errors"
	"sort"
	"time"

	"aquatic-genetic-target-evidence-vault/internal/adjudicate"
	"aquatic-genetic-target-evidence-vault/internal/assay"
	"aquatic-genetic-target-evidence-vault/internal/curve"
	"aquatic-genetic-target-evidence-vault/internal/evidence"
	"aquatic-genetic-target-evidence-vault/internal/ingest"
)

type Store interface {
	assay.Store
	evidence.Repository
	ListVariants(ctx context.Context, revisionID string) ([]ingest.Variant, error)
	ListEvents(ctx context.Context, revisionID string) ([]string, error)
	SaveAnalysisResults(ctx context.Context, revisionID string, results evidence.AnalysisResults) error
	AppendEvent(ctx context.Context, revisionID, from, to string, version int, reason string, at time.Time) error
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now}
}

func (s *Service) SetClock(clock func() time.Time) {
	if clock != nil {
		s.now = clock
	}
}

func (s *Service) Run(ctx context.Context, revisionID string, expectedVersion int) (evidence.AnalysisResults, evidence.Archive, error) {
	revision, err := s.store.GetRevision(ctx, revisionID)
	if err != nil {
		return evidence.AnalysisResults{}, evidence.Archive{}, err
	}
	if revision.Version != expectedVersion {
		return evidence.AnalysisResults{}, evidence.Archive{}, errors.New("VERSION_CONFLICT")
	}
	if revision.Status != assay.StatusReady && revision.Status != assay.StatusAnalyzing {
		return evidence.AnalysisResults{}, evidence.Archive{}, errors.New("ILLEGAL_TRANSITION")
	}
	startStatus := revision.Status
	revision.Status = assay.StatusAnalyzing
	revision.Version++
	if err := s.store.SaveRevision(ctx, revision); err != nil {
		return evidence.AnalysisResults{}, evidence.Archive{}, err
	}
	_ = s.store.AppendEvent(ctx, revision.ID, string(startStatus), string(revision.Status), revision.Version, "ANALYSIS_STARTED", s.now())
	variants, err := s.store.ListVariants(ctx, revision.ID)
	if err != nil {
		return evidence.AnalysisResults{}, evidence.Archive{}, err
	}
	results := QuantifyRevision(revision, variants)
	terminal := assay.StatusCompleted
	reason := "ANALYSIS_COMPLETED"
	if !results.Quality.Passed {
		terminal = assay.StatusInvalidated
		reason = "QUALITY_INVALIDATED"
	}
	revision.Status = terminal
	revision.Version++
	if err := s.store.SaveAnalysisResults(ctx, revision.ID, results); err != nil {
		return evidence.AnalysisResults{}, evidence.Archive{}, err
	}
	if err := s.store.SaveRevision(ctx, revision); err != nil {
		return evidence.AnalysisResults{}, evidence.Archive{}, err
	}
	_ = s.store.AppendEvent(ctx, revision.ID, string(assay.StatusAnalyzing), string(terminal), revision.Version, reason, s.now())
	events, _ := s.store.ListEvents(ctx, revision.ID)
	archive, err := evidence.BuildArchive(revision, variants, results.Curves, results.Quality, results.Calls, events, s.now())
	if err != nil {
		return evidence.AnalysisResults{}, evidence.Archive{}, err
	}
	if err := s.store.Seal(ctx, archive); err != nil {
		return evidence.AnalysisResults{}, evidence.Archive{}, err
	}
	return results, archive, nil
}

func QuantifyRevision(revision assay.Revision, variants []ingest.Variant) evidence.AnalysisResults {
	idx := assay.IndexLayout(revision)
	q := curve.Quantifier{
		BaselineStart: revision.Criteria.BaselineStart,
		BaselineEnd:   revision.Criteria.BaselineEnd,
		Threshold:     revision.Criteria.FluorescenceThreshold,
		ConfirmCycles: revision.Criteria.ConfirmCycles,
		MaxCycle:      revision.Criteria.MaxCycle,
	}
	pointsByWell := buildPointsByWell(variants)
	curvesByWell := map[string]curve.Result{}
	var curves []curve.Result
	for _, well := range sortedWells(idx.ByWell) {
		result := q.QuantifyWell(well.Well, pointsByWell[well.Well])
		curvesByWell[well.Well] = result
		curves = append(curves, result)
	}
	standard := evaluateStandards(idx, curvesByWell, revision.Criteria)
	quality := adjudicate.EvaluateGlobalControls(adjudicate.ControlInputs{
		BlankCurves:    curvesForWells(idx.Blanks, curvesByWell),
		PositiveCurves: curvesForWells(idx.Positives, curvesByWell),
		CutoffCycle:    revision.Criteria.CutoffCycle,
		PositiveMin:    revision.Criteria.PositiveCqMin,
		PositiveMax:    revision.Criteria.PositiveCqMax,
		Standard:       standard,
	})
	calls := decideSamples(revision, idx, curvesByWell, quality)
	return evidence.AnalysisResults{Curves: curves, Standard: standard, Quality: quality, Calls: calls}
}

func buildPointsByWell(variants []ingest.Variant) map[string][]curve.Point {
	collapsed := map[string]map[int]curve.Point{}
	conflictedKeys := map[ingest.ReadingKey]bool{}
	for _, variant := range variants {
		if variant.Status == ingest.VariantConflict {
			conflictedKeys[variant.Reading.Key] = true
		}
	}
	for _, variant := range variants {
		status := curve.PointRejected
		switch variant.Status {
		case ingest.VariantAccepted:
			status = curve.PointAccepted
		case ingest.VariantConflict:
			status = curve.PointConflict
		default:
			status = curve.PointRejected
		}
		if conflictedKeys[variant.Reading.Key] {
			status = curve.PointConflict
		}
		point := curve.Point{Cycle: variant.Reading.Key.Cycle, Fluorescence: variant.Reading.Fluorescence, Status: status}
		if _, ok := collapsed[variant.Reading.Key.Well]; !ok {
			collapsed[variant.Reading.Key.Well] = map[int]curve.Point{}
		}
		existing, ok := collapsed[variant.Reading.Key.Well][variant.Reading.Key.Cycle]
		if !ok || existing.Status != curve.PointConflict {
			collapsed[variant.Reading.Key.Well][variant.Reading.Key.Cycle] = point
		}
	}
	out := map[string][]curve.Point{}
	for well, byCycle := range collapsed {
		for _, point := range byCycle {
			out[well] = append(out[well], point)
		}
	}
	for well := range out {
		sort.Slice(out[well], func(i, j int) bool { return out[well][i].Cycle < out[well][j].Cycle })
	}
	return out
}

func evaluateStandards(idx assay.LayoutIndex, curves map[string]curve.Result, criteria assay.Criteria) adjudicate.StandardCurveResult {
	var points []adjudicate.StandardPoint
	reasons := []adjudicate.Reason{}
	levels := make([]int, 0, len(idx.Standards))
	for level := range idx.Standards {
		levels = append(levels, level)
	}
	sort.Ints(levels)
	for _, level := range levels {
		validAtLevel := 0
		var cqs []curve.Fixed
		for _, well := range idx.Standards[level] {
			result := curves[well.Well]
			if result.Valid && result.Crossed {
				validAtLevel++
				cqs = append(cqs, result.ThresholdCycle)
			}
		}
		if validAtLevel < 2 {
			reasons = append(reasons, adjudicate.NewReason(adjudicate.PriorityCriticalControl, "", "", 0, "STANDARD_LEVEL_INCOMPLETE"))
			continue
		}
		points = append(points, adjudicate.StandardPoint{Level: level, Cq: curve.Mean(cqs)})
	}
	if len(reasons) > 0 {
		adjudicate.SortReasons(reasons)
		return adjudicate.StandardCurveResult{Passed: false, Reasons: reasons}
	}
	return adjudicate.Regress(points, criteria.StandardSlopeMin, criteria.StandardSlopeMax, criteria.StandardR2Min)
}

func decideSamples(revision assay.Revision, idx assay.LayoutIndex, curves map[string]curve.Result, quality adjudicate.GlobalQuality) []adjudicate.SampleCall {
	var calls []adjudicate.SampleCall
	for _, sampleID := range idx.SampleIDs() {
		sample := idx.SampleByID[sampleID]
		if !quality.Passed {
			call := adjudicate.SampleCall{SampleID: sampleID, Outcome: adjudicate.OutcomeSuppressed, Reasons: append([]adjudicate.Reason(nil), quality.Reasons...)}
			adjudicate.SortReasons(call.Reasons)
			calls = append(calls, call)
			continue
		}
		call := adjudicate.DecideSample(adjudicate.SampleInput{
			SampleID:               sampleID,
			TargetReplicates:       curvesForWells(idx.Targets[sampleID], curves),
			Inhibition:             curves[idx.Inhibitions[sampleID].Well],
			InhibitionReference:    sample.InhibitionReference,
			InhibitionMaxDelta:     revision.Criteria.InhibitionMaxDelta,
			MaxDetectionCq:         revision.Criteria.MaxDetectionCq,
			DetectionMinReplicates: revision.Criteria.DetectionMinReplicates,
		})
		calls = append(calls, call)
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].SampleID < calls[j].SampleID })
	return calls
}

func curvesForWells(wells []assay.WellAssignment, curves map[string]curve.Result) []curve.Result {
	out := make([]curve.Result, 0, len(wells))
	for _, well := range wells {
		out = append(out, curves[well.Well])
	}
	return out
}

func sortedWells(wells map[string]assay.WellAssignment) []assay.WellAssignment {
	out := make([]assay.WellAssignment, 0, len(wells))
	for _, well := range wells {
		out = append(out, well)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Well < out[j].Well })
	return out
}

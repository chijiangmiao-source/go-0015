package evidence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"

	"aquatic-genetic-target-evidence-vault/internal/adjudicate"
	"aquatic-genetic-target-evidence-vault/internal/curve"
)

type AnalysisResults struct {
	Curves   []curve.Result                 `json:"curves"`
	Standard adjudicate.StandardCurveResult `json:"standard"`
	Quality  adjudicate.GlobalQuality       `json:"quality"`
	Calls    []adjudicate.SampleCall        `json:"calls"`
}

func (s *SQLiteStore) SaveAnalysisResults(ctx context.Context, revisionID string, results AnalysisResults) error {
	normalizeResults(&results)
	return s.Transact(ctx, func(tx Transaction) error {
		if err := tx.Exec(ctx, `DELETE FROM curve_results WHERE revision_id=?`, revisionID); err != nil {
			return err
		}
		if err := tx.Exec(ctx, `DELETE FROM sample_calls WHERE revision_id=?`, revisionID); err != nil {
			return err
		}
		for _, result := range results.Curves {
			body, err := json.Marshal(result)
			if err != nil {
				return err
			}
			if err := tx.Exec(ctx, `INSERT INTO curve_results(revision_id,well,document_json) VALUES(?,?,?)`, revisionID, result.Well, body); err != nil {
				return err
			}
		}
		standard, err := json.Marshal(results.Standard)
		if err != nil {
			return err
		}
		quality, err := json.Marshal(results.Quality)
		if err != nil {
			return err
		}
		if err := tx.Exec(ctx, `INSERT INTO standard_curve_results(revision_id,document_json) VALUES(?,?) ON CONFLICT(revision_id) DO UPDATE SET document_json=excluded.document_json`, revisionID, standard); err != nil {
			return err
		}
		if err := tx.Exec(ctx, `INSERT INTO quality_results(revision_id,document_json) VALUES(?,?) ON CONFLICT(revision_id) DO UPDATE SET document_json=excluded.document_json`, revisionID, quality); err != nil {
			return err
		}
		for _, call := range results.Calls {
			body, err := json.Marshal(call)
			if err != nil {
				return err
			}
			if err := tx.Exec(ctx, `INSERT INTO sample_calls(revision_id,sample_id,document_json) VALUES(?,?,?)`, revisionID, call.SampleID, body); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SQLiteStore) GetAnalysisResults(ctx context.Context, revisionID string) (AnalysisResults, error) {
	curves, err := s.GetCurves(ctx, revisionID)
	if err != nil {
		return AnalysisResults{}, err
	}
	quality, err := s.GetQuality(ctx, revisionID)
	if err != nil {
		return AnalysisResults{}, err
	}
	calls, err := s.GetCalls(ctx, revisionID)
	if err != nil {
		return AnalysisResults{}, err
	}
	standard, err := s.GetStandard(ctx, revisionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return AnalysisResults{}, err
	}
	return AnalysisResults{Curves: curves, Standard: standard, Quality: quality, Calls: calls}, nil
}

func (s *SQLiteStore) GetCurves(ctx context.Context, revisionID string) ([]curve.Result, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT document_json FROM curve_results WHERE revision_id=? ORDER BY well`, revisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []curve.Result
	for rows.Next() {
		var body []byte
		var result curve.Result
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &result); err != nil {
			return nil, err
		}
		out = append(out, result)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetStandard(ctx context.Context, revisionID string) (adjudicate.StandardCurveResult, error) {
	var body []byte
	err := s.db.QueryRowContext(ctx, `SELECT document_json FROM standard_curve_results WHERE revision_id=?`, revisionID).Scan(&body)
	if err != nil {
		return adjudicate.StandardCurveResult{}, err
	}
	var result adjudicate.StandardCurveResult
	if err := json.Unmarshal(body, &result); err != nil {
		return adjudicate.StandardCurveResult{}, err
	}
	return result, nil
}

func (s *SQLiteStore) GetQuality(ctx context.Context, revisionID string) (adjudicate.GlobalQuality, error) {
	var body []byte
	err := s.db.QueryRowContext(ctx, `SELECT document_json FROM quality_results WHERE revision_id=?`, revisionID).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return adjudicate.GlobalQuality{}, errors.New("NOT_FOUND")
	}
	if err != nil {
		return adjudicate.GlobalQuality{}, err
	}
	var quality adjudicate.GlobalQuality
	if err := json.Unmarshal(body, &quality); err != nil {
		return adjudicate.GlobalQuality{}, err
	}
	return quality, nil
}

func (s *SQLiteStore) GetCalls(ctx context.Context, revisionID string) ([]adjudicate.SampleCall, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT document_json FROM sample_calls WHERE revision_id=? ORDER BY sample_id`, revisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []adjudicate.SampleCall
	for rows.Next() {
		var body []byte
		var call adjudicate.SampleCall
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &call); err != nil {
			return nil, err
		}
		out = append(out, call)
	}
	return out, rows.Err()
}

func normalizeResults(results *AnalysisResults) {
	sort.Slice(results.Curves, func(i, j int) bool { return results.Curves[i].Well < results.Curves[j].Well })
	sort.Slice(results.Calls, func(i, j int) bool { return results.Calls[i].SampleID < results.Calls[j].SampleID })
	adjudicate.SortReasons(results.Quality.Reasons)
	for i := range results.Calls {
		adjudicate.SortReasons(results.Calls[i].Reasons)
	}
}

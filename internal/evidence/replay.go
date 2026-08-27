package evidence

import (
	"context"
	"errors"
)

type ReplayResult struct {
	RevisionID string `json:"revision_id"`
	Expected   string `json:"expected"`
	Actual     string `json:"actual"`
	Matched    bool   `json:"matched"`
}

func Replay(ctx context.Context, repo Repository, rebuilt Archive) (ReplayResult, error) {
	stored, err := repo.GetArchive(ctx, rebuilt.RevisionID)
	if err != nil {
		return ReplayResult{}, err
	}
	result := ReplayResult{RevisionID: rebuilt.RevisionID, Expected: stored.SHA256, Actual: rebuilt.SHA256, Matched: stored.SHA256 == rebuilt.SHA256}
	if !result.Matched {
		return result, errors.New("EVIDENCE_REPLAY_MISMATCH")
	}
	return result, nil
}

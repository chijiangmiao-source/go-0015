package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

var ErrIdempotencyConflict = errors.New("IDEMPOTENCY_CONFLICT")

type IdempotencyRecord struct {
	Scope       string
	Endpoint    string
	Key         string
	RequestHash string
	Response    any
	StatusCode  int
	RevisionID  string
	CreatedAt   time.Time
}

func RequestHash(v any) (string, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}

func CheckReplay(existing IdempotencyRecord, requestHash string) (any, int, error) {
	if existing.RequestHash != requestHash {
		return nil, 409, ErrIdempotencyConflict
	}
	return existing.Response, existing.StatusCode, nil
}

func NewIdempotencyRecord(scope, endpoint, key, requestHash, revisionID string, status int, response any, at time.Time) IdempotencyRecord {
	return IdempotencyRecord{
		Scope: scope, Endpoint: endpoint, Key: key, RequestHash: requestHash,
		Response: response, StatusCode: status, RevisionID: revisionID, CreatedAt: at.UTC(),
	}
}

type IdempotencyStore interface {
	StoreIdempotency(ctx context.Context, record IdempotencyRecord) error
	LookupIdempotency(ctx context.Context, scope, endpoint, key string) (IdempotencyRecord, bool, error)
}

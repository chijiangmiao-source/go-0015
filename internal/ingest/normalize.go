package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"aquatic-genetic-target-evidence-vault/internal/curve"
)

type RawReading struct {
	RevisionID    string `json:"revision_id"`
	InstrumentRun string `json:"instrument_run"`
	Well          string `json:"well"`
	Cycle         int    `json:"cycle"`
	Channel       string `json:"channel"`
	Fluorescence  string `json:"fluorescence"`
}

type Boundary struct {
	KnownWells map[string]bool
	MaxCycle   int
	MaxSignal  curve.Fixed
}

func Normalize(raw RawReading, boundary Boundary) (Reading, string, error) {
	if raw.Well == "" || !boundary.KnownWells[raw.Well] {
		return Reading{}, "UNKNOWN_WELL", fmt.Errorf("well %s is outside the frozen layout", raw.Well)
	}
	if raw.Cycle < 1 || raw.Cycle > boundary.MaxCycle {
		return Reading{}, "CYCLE_OUT_OF_RANGE", fmt.Errorf("cycle %d is outside 1..%d", raw.Cycle, boundary.MaxCycle)
	}
	value, err := curve.ParseFixed(raw.Fluorescence)
	if err != nil {
		return Reading{}, "BAD_PRECISION", err
	}
	if value < 0 || value > boundary.MaxSignal {
		return Reading{}, "SIGNAL_OUT_OF_RANGE", fmt.Errorf("fluorescence is outside allowed range")
	}
	if math.IsInf(float64(value), 0) || math.IsNaN(float64(value)) {
		return Reading{}, "NON_FINITE", fmt.Errorf("fluorescence must be finite")
	}
	r := Reading{Key: ReadingKey{
		RevisionID: raw.RevisionID, InstrumentRun: raw.InstrumentRun, Well: raw.Well, Cycle: raw.Cycle, Channel: raw.Channel,
	}, Fluorescence: value}
	data, _ := json.Marshal(r)
	sum := sha256.Sum256(data)
	r.PayloadHash = hex.EncodeToString(sum[:])
	return r, "ACCEPTED", nil
}

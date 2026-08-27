package ingest

import "aquatic-genetic-target-evidence-vault/internal/curve"

type ReadingKey struct {
	RevisionID    string `json:"revision_id"`
	InstrumentRun string `json:"instrument_run"`
	Well          string `json:"well"`
	Cycle         int    `json:"cycle"`
	Channel       string `json:"channel"`
}

type Reading struct {
	Key          ReadingKey  `json:"key"`
	Fluorescence curve.Fixed `json:"fluorescence"`
	PayloadHash  string      `json:"payload_hash,omitempty"`
}

type VariantStatus string

const (
	VariantAccepted VariantStatus = "ACCEPTED"
	VariantConflict VariantStatus = "CONFLICT"
	VariantRejected VariantStatus = "REJECTED"
)

type Variant struct {
	Reading        Reading       `json:"reading"`
	Status         VariantStatus `json:"status"`
	DuplicateCount int           `json:"duplicate_count"`
	Code           string        `json:"code,omitempty"`
}

type BatchStats struct {
	Accepted   int          `json:"accepted"`
	Duplicate  int          `json:"duplicate"`
	Conflicted int          `json:"conflicted"`
	Rejected   int          `json:"rejected"`
	Items      []ItemResult `json:"items"`
}

type ItemResult struct {
	Key    ReadingKey `json:"key"`
	Code   string     `json:"code"`
	Status string     `json:"status"`
}

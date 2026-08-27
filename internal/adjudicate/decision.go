package adjudicate

import "sort"

type ReasonPriority int

const (
	PriorityCancelled ReasonPriority = iota + 1
	PriorityCriticalControl
	PriorityReadingIntegrity
	PrioritySampleInhibition
	PriorityReplicateConsensus
)

type Reason struct {
	Priority ReasonPriority `json:"priority"`
	SampleID string         `json:"sample_id,omitempty"`
	Well     string         `json:"well,omitempty"`
	Cycle    int            `json:"cycle,omitempty"`
	Code     string         `json:"code"`
}

func NewReason(priority ReasonPriority, sampleID, well string, cycle int, code string) Reason {
	return Reason{Priority: priority, SampleID: sampleID, Well: well, Cycle: cycle, Code: code}
}

func SortReasons(reasons []Reason) {
	sort.SliceStable(reasons, func(i, j int) bool {
		a, b := reasons[i], reasons[j]
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if a.SampleID != b.SampleID {
			return a.SampleID < b.SampleID
		}
		if a.Well != b.Well {
			return a.Well < b.Well
		}
		if a.Cycle != b.Cycle {
			return a.Cycle < b.Cycle
		}
		return a.Code < b.Code
	})
}

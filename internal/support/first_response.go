package support

import "time"

type FirstResponseSLA struct {
	DueAt           time.Time  `json:"due_at"`
	EscalatedAt     *time.Time `json:"escalated_at,omitempty"`
	RespondedAt     *time.Time `json:"responded_at,omitempty"`
	MessageSequence int64      `json:"message_sequence,omitempty"`
	State           string     `json:"state" enum:"running,overdue,met,breached,canceled"`
}

func firstResponseSLA(due time.Time, responded *time.Time, sequence int64, closed *time.Time, now time.Time) *FirstResponseSLA {
	result := &FirstResponseSLA{DueAt: due, RespondedAt: responded, MessageSequence: sequence, State: "running"}
	switch {
	case responded != nil && responded.Before(due):
		result.State = "met"
	case responded != nil:
		result.State = "breached"
	case closed != nil && closed.Before(due):
		result.State = "canceled"
	case closed != nil:
		result.State = "breached"
	case !now.Before(due):
		result.State = "overdue"
	}
	return result
}

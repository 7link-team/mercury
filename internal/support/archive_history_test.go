package support

import "testing"

// TestArchiveHistory pages an archived conversation forward from a sequence
// and backward from one, the way the live messages table is paged.
func TestArchiveHistory(t *testing.T) {
	object := &archiveObject{}
	for seq := int64(1); seq <= 120; seq++ {
		object.Messages = append(object.Messages, archivedMessage{Seq: seq, Body: "m"})
	}
	sequences := func(messages []Message) (first, last int64, count int) {
		if len(messages) == 0 {
			return 0, 0, 0
		}
		return messages[0].Sequence, messages[len(messages)-1].Sequence, len(messages)
	}
	for name, test := range map[string]struct {
		after, before      int64
		limit              int
		first, last, count int64
	}{
		"first page":            {0, 0, 50, 1, 50, 50},
		"after a sequence":      {100, 0, 50, 101, 120, 20},
		"newest page":           {0, 121, 50, 71, 120, 50},
		"older page":            {0, 71, 50, 21, 70, 50},
		"oldest page":           {0, 21, 50, 1, 20, 20},
		"before the first":      {0, 1, 50, 0, 0, 0},
		"between two sequences": {10, 30, 5, 25, 29, 5},
	} {
		first, last, count := sequences(object.history(test.after, test.before, test.limit))
		if first != test.first || last != test.last || int64(count) != test.count {
			t.Errorf("%s: %d..%d (%d), want %d..%d (%d)", name, first, last, count, test.first, test.last, test.count)
		}
	}
}

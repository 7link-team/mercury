package support

import (
	"sevenlink.im/pkg/guid"
	"testing"
)

func TestConversationReadPolicy(t *testing.T) {
	c := Conversation{RequesterID: 1, AgentID: 3}
	for _, tc := range []struct {
		id      guid.ID
		role    string
		allowed bool
	}{
		{1, "guest", true},
		{2, "guest", false},
		{3, "agent", true},
		{4, "agent", false},
		{3, "unknown", false},
	} {
		if got := c.readableBy(actor{id: tc.id, role: tc.role}); got != tc.allowed {
			t.Errorf("%s (%s) read permission: %v", tc.id, tc.role, got)
		}
	}
}

func TestValidText(t *testing.T) {
	if validText(" ", 5) || validText("你好你好", 3) || validText("\xff", 2) || !validText("你好", 2) {
		t.Fatal("unexpected Unicode or empty-text validation")
	}
}

package support

import "testing"

func TestConversationReadPolicy(t *testing.T) {
	c := Conversation{RequesterID: "guest-1", AgentID: "agent-1"}
	for _, tc := range []struct {
		id, role string
		allowed  bool
	}{
		{"guest-1", "guest", true},
		{"guest-2", "guest", false},
		{"agent-1", "agent", true},
		{"agent-2", "agent", false},
		{"agent-1", "unknown", false},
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

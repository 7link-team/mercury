package support

import "testing"

func TestSingleLineRefusesSpoofingCharacters(t *testing.T) {
	override := string(rune(0x202E)) // right-to-left override
	for value, want := range map[string]bool{
		"Order 1001":                     true,
		"订单 1001":                        true,
		"invoice" + override + "fdp.exe": false,
		"line\r\nBcc: someone":           false,
		"isolate" + string(rune(0x2067)): false,
		"":                               false,
	} {
		if got := singleLine(value, 160); got != want {
			t.Errorf("singleLine(%q) = %v, want %v", value, got, want)
		}
	}
}

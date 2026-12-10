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

// TestFulltextTerms requires each run of two or more letters or digits as a
// phrase; operators and quotes never reach the full-text query.
func TestFulltextTerms(t *testing.T) {
	for query, want := range map[string]string{
		"退货运费":          `+"退货运费"`,
		"main gate":     `+"main" +"gate"`,
		"SKU-1234":      `+"SKU" +"1234"`,
		`a "b" c+d -e*`: ``,
		"退":             ``,
		`refund" OR "x`: `+"refund" +"OR"`,
	} {
		if got := fulltextTerms(query); got != want {
			t.Errorf("fulltextTerms(%q) = %q, want %q", query, got, want)
		}
	}
}

package support

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestQuickReplyPlaceholders(t *testing.T) {
	for value, want := range map[string]bool{
		"":                                    true,
		"Hello {customer_name}":               true,
		"{agent_name} of {organization_name}": true,
		"About {product_title}.":              true,
		"{customer_name}{customer_name}":      true,
		"Hi {Customer_Name}":                  false,
		"Hi {customer_email}":                 false,
		"Hi {}":                               false,
		"Hi {customer_name":                   false,
		"Hi customer_name}":                   false,
		"{{customer_name}}":                   false,
		"JSON {\"a\": 1}":                     false,
	} {
		if got := knownPlaceholders(value); got != want {
			t.Errorf("knownPlaceholders(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestQuickReplyTexts(t *testing.T) {
	texts := QuickReplyTexts{ZhCN: "  第一行\r\n第二行  ", EnUS: " ", MsMY: ""}
	if !normalizeTexts(&texts) || texts.ZhCN != "第一行\n第二行" || texts.EnUS != "" {
		t.Fatalf("normalized texts: %+v", texts)
	}
	for name, texts := range map[string]QuickReplyTexts{
		"none":         {},
		"blank":        {EnUS: " \n "},
		"too long":     {MsMY: strings.Repeat("a", 2001)},
		"tab":          {EnUS: "a\tb"},
		"isolate":      {EnUS: "a⁦b"},
		"invalid UTF8": {EnUS: "a\xffb"},
	} {
		if normalizeTexts(&texts) {
			t.Errorf("%s accepted", name)
		}
	}
	if texts := (QuickReplyTexts{ZhCN: strings.Repeat("好", 2000)}); !normalizeTexts(&texts) {
		t.Error("2,000 characters refused")
	}
}

func TestQuickReplyCursor(t *testing.T) {
	cursor := quickReplyCursor{level: 2, shared: 1, uses: maxUseCount, id: 42, title: "Refund | 退款"}
	decoded, err := decodeQuickReplyCursor(cursor.encode())
	if err != nil || decoded != cursor {
		t.Fatalf("round trip: %+v %v", decoded, err)
	}
	for _, raw := range []string{"", "1|0|0|1", "4|0|0|1|t", "0|2|0|1|t", "0|0|-1|1|t", "0|0|0|0|t", "0|0|0|1|", "x|0|0|1|t",
		"0|0|4294967296|1|t", "0|0|0|1|" + strings.Repeat("t", 81)} {
		if _, err := decodeQuickReplyCursor(base64.RawURLEncoding.EncodeToString([]byte(raw))); err == nil {
			t.Errorf("cursor %q accepted", raw)
		}
	}
	if _, err := decodeQuickReplyCursor("not base64!"); err == nil {
		t.Error("malformed cursor accepted")
	}
}

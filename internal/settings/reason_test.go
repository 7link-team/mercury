package settings

import "testing"

func TestValidReason(t *testing.T) {
	for reason, want := range map[string]bool{
		"调整 GeoIP 更新频率":             true,
		"Raise the limit":           true,
		"":                          false,
		"   ":                       false,
		"bad\nline":                 false,
		string(rune(0xFFFD)) + "乱码": false, // what JSON decoding makes of GBK bytes
	} {
		if got := validReason(reason); got != want {
			t.Errorf("validReason(%q) = %v, want %v", reason, got, want)
		}
	}
}

package support

import "testing"

func TestTrustedClientAddresses(t *testing.T) {
	proxies, err := ParseTrustedProxies("10.0.0.0/8, fd00::/8")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ peer, header, want string }{
		{"198.51.100.4:4444", "203.0.113.10", "198.51.100.4"},
		{"10.0.0.1:4444", "192.0.2.50, 10.1.0.2", "192.0.2.50"},
		{"10.0.0.1:4444", "malformed", "10.0.0.1"},
		{"[fd00::1]:4444", "2001:db8::8", "2001:db8::8"},
		{"[::ffff:198.51.100.4]:4444", "", "198.51.100.4"},
	} {
		if got := proxies.source(tc.peer, tc.header); got != tc.want {
			t.Errorf("source(%q, %q) = %q, want %q", tc.peer, tc.header, got, tc.want)
		}
	}
	if _, err := ParseTrustedProxies("0.0.0.0/0"); err == nil {
		t.Fatal("must reject trusting every IPv4 client")
	}
}

func TestLimitSourceGroupsIPv6ByPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"198.51.100.4":           "198.51.100.4",
		"2001:db8:1:2:aaaa::1":   "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::999": "2001:db8:1:2::/64",
		"unknown":                "unknown",
	} {
		if got := limitSource(in); got != want {
			t.Errorf("limitSource(%q) = %q, want %q", in, got, want)
		}
	}
}

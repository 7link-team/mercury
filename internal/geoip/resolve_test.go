package geoip

import (
	"errors"
	"net/netip"
	"reflect"
	"sync"
	"testing"
)

type fixed struct {
	answer Answer
	closed bool
}

func (f *fixed) Lookup(netip.Addr) (Answer, bool) { return f.answer, f.answer != Answer{} }
func (f *fixed) Close() error                     { f.closed = true; return nil }

func TestChooseCountryByWeightedVote(t *testing.T) {
	cases := []struct {
		name  string
		votes []vote
		want  Location
	}{
		{"single", []vote{{"dbip", DBIP, Answer{"MY", "Penang", "Kepala Batas", 0}}},
			Location{"MY", "Penang", "Kepala Batas", []string{"dbip"}, 1}},
		{"majority beats the heaviest single database",
			[]vote{{"geolite2", GeoLite2, Answer{"SG", "", "Singapore", 0}}, {"dbip", DBIP, Answer{"MY", "Johor", "Johor Bahru", 0}}, {"ip2location", IP2Location, Answer{"MY", "Johor", "Johor Bahru", 0}}},
			Location{"MY", "Johor", "Johor Bahru", []string{"dbip", "ip2location"}, 3}},
		{"ip2region is trusted for mainland China",
			[]vote{{"geolite2", GeoLite2, Answer{"HK", "", "Hong Kong", 0}}, {"ip2region", IP2Region, Answer{"CN", "广东省", "深圳市", 0}}},
			Location{"CN", "广东省", "深圳市", []string{"ip2region"}, 2}},
		{"ip2region is weak outside China",
			[]vote{{"ip2region", IP2Region, Answer{"US", "", "", 0}}, {"dbip", DBIP, Answer{"CA", "Ontario", "Toronto", 0}}},
			Location{"CA", "Ontario", "Toronto", []string{"dbip"}, 2}},
		{"tie goes to the first database",
			[]vote{{"dbip-a", DBIP, Answer{"MY", "", "", 0}}, {"dbip-b", DBIP, Answer{"TH", "", "", 0}}},
			Location{"MY", "", "", []string{"dbip"}, 2}},
		{"a wide radius hides a city nobody else names",
			[]vote{{"geolite2", GeoLite2, Answer{"MY", "Sabah", "Kota Kinabalu", 200}}, {"dbip", DBIP, Answer{"MY", "Sabah", "", 0}}},
			Location{"MY", "Sabah", "", []string{"geolite2", "dbip"}, 2}},
		{"a wide radius keeps a city another database confirms",
			[]vote{{"geolite2", GeoLite2, Answer{"MY", "Sabah", "Kota Kinabalu", 200}}, {"dbip", DBIP, Answer{"MY", "Sabah", "Kota Kinabalu", 0}}},
			Location{"MY", "Sabah", "Kota Kinabalu", []string{"geolite2", "dbip"}, 2}},
		{"agreed city beats a lone heavier answer",
			[]vote{{"geolite2", GeoLite2, Answer{"MY", "Selangor", "Shah Alam", 0}}, {"dbip", DBIP, Answer{"MY", "Kuala Lumpur", "Kuala Lumpur (Kampung Attap)", 0}}, {"ip2location", IP2Location, Answer{"MY", "Kuala Lumpur", "Kuala Lumpur", 0}}},
			Location{"MY", "Kuala Lumpur", "Kuala Lumpur (Kampung Attap)", []string{"geolite2", "dbip", "ip2location"}, 3}},
		{"heavier database wins when nobody agrees",
			[]vote{{"dbip", DBIP, Answer{"MY", "Sabah", "Inanam", 0}}, {"geolite2", GeoLite2, Answer{"MY", "Sabah", "Kota Kinabalu", 0}}},
			Location{"MY", "Sabah", "Kota Kinabalu", []string{"geolite2", "dbip"}, 2}},
		{"details from a lighter database fill a country-only answer",
			[]vote{{"geolite2", GeoLite2, Answer{"MY", "", "", 0}}, {"dbip", DBIP, Answer{"MY", "Kuala Lumpur", "Seputeh", 0}}},
			Location{"MY", "Kuala Lumpur", "Seputeh", []string{"geolite2", "dbip"}, 2}},
		{"a city outside the chosen region is dropped",
			[]vote{{"geolite2", GeoLite2, Answer{"MY", "Sabah", "", 0}}, {"ip2location", IP2Location, Answer{"MY", "Sabah", "", 0}}, {"dbip", DBIP, Answer{"MY", "Sarawak", "Kuching", 0}}},
			Location{"MY", "Sabah", "", []string{"geolite2", "dbip", "ip2location"}, 3}},
		{"a city beats a country-only answer of equal weight",
			[]vote{{"ip2location", IP2Location, Answer{"MY", "", "", 0}}, {"dbip", DBIP, Answer{"MY", "Perak", "Ipoh", 0}}},
			Location{"MY", "Perak", "Ipoh", []string{"dbip", "ip2location"}, 2}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, found := choose(c.votes)
			if !found || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
	got, _ := choose([]vote{{"ip2region-v4", IP2Region, Answer{"CN", "", "", 0}}, {"ip2region-v6", IP2Region, Answer{"CN", "", "", 0}}})
	if !reflect.DeepEqual(got.Sources, []string{"ip2region"}) {
		t.Fatalf("files of one family count once: %+v", got)
	}
	if _, found := choose(nil); found {
		t.Fatal("no votes means no location")
	}
}

func TestSamePlace(t *testing.T) {
	for _, pair := range [][2]string{{"Kuala Lumpur", "kuala lumpur (Kampung Attap)"}, {"广东省", "广东"}, {"深圳市", "深圳"}, {"Penang", "PENANG"}, {"Johor Bahru", "Johor-Bahru"}} {
		if !same(pair[0], pair[1]) {
			t.Errorf("%q and %q should match", pair[0], pair[1])
		}
	}
	for _, pair := range [][2]string{{"", ""}, {"Johor", "Johor Bahru"}, {"Penang", "Perak"}} {
		if same(pair[0], pair[1]) {
			t.Errorf("%q and %q should differ", pair[0], pair[1])
		}
	}
}

func TestResolverInstallAndReplace(t *testing.T) {
	var r Resolver
	ip := netip.MustParseAddr("60.48.10.10")
	if _, found := r.Locate(ip); found {
		t.Fatal("an empty resolver finds nothing")
	}
	first := &fixed{answer: Answer{"MY", "Kuala Lumpur", "", 0}}
	if err := r.Install("dbip", DBIP, first); err != nil {
		t.Fatal(err)
	}
	if err := r.Install("geolite2", GeoLite2, &fixed{answer: Answer{"my", "", "", 0}}); err != nil {
		t.Fatal(err)
	}
	got, found := r.Locate(ip)
	if !found || got.CountryCode != "MY" || got.Region != "Kuala Lumpur" || got.Checked != 2 {
		t.Fatalf("got %+v", got)
	}
	second := &fixed{answer: Answer{"MY", "Kuala Lumpur", "Seputeh", 0}}
	if err := r.Install("dbip", DBIP, second); err != nil || !first.closed {
		t.Fatalf("replacing must close the old database: %v", err)
	}
	if got, _ = r.Locate(ip); got.City != "Seputeh" || !r.Loaded("dbip") || r.Loaded("ip2region") {
		t.Fatalf("got %+v", got)
	}
	for _, private := range []string{"10.0.0.1", "127.0.0.1", "192.168.1.1", "::1", "fe80::1"} {
		if _, found := r.Locate(netip.MustParseAddr(private)); found {
			t.Fatalf("%s must not be located", private)
		}
	}
	if err := r.Close(); err != nil || !second.closed {
		t.Fatal("close must close every database")
	}
}

type failing struct{ fixed }

func (f *failing) Close() error { return errors.New("busy") }

func TestResolverConcurrentReplace(t *testing.T) {
	var r Resolver
	ip := netip.MustParseAddr("1.32.10.20")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() { defer wg.Done(); _ = r.Install("dbip", DBIP, &fixed{answer: Answer{"MY", "", "", 0}}) }()
		go func() { defer wg.Done(); r.Locate(ip) }()
	}
	wg.Wait()
	if err := r.Install("x", DBIP, &failing{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err == nil {
		t.Fatal("close reports the first error")
	}
}

package support

import (
	"net/netip"
	"os"
	"testing"
)

// Set IM_TEST_GEOIP_DB to a DB-IP Lite or GeoLite2 City database to verify lookups.
func TestOpenGeoIP(t *testing.T) {
	path := os.Getenv("IM_TEST_GEOIP_DB")
	if path == "" {
		t.Skip("IM_TEST_GEOIP_DB is unset")
	}
	locator, closeGeo, err := OpenGeoIP(path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeGeo()
	location, found := locator.Locate(netip.MustParseAddr("8.8.8.8"))
	if !found || location.CountryCode != "US" || location.Region == "" || location.City == "" {
		t.Fatalf("unexpected location: %+v", location)
	}
	if _, found := locator.Locate(netip.MustParseAddr("10.0.0.1")); found {
		t.Fatal("private addresses have no location")
	}
	if _, _, err := OpenGeoIP(path + ".missing"); err == nil {
		t.Fatal("a missing database must fail")
	}
}

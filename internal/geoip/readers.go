package geoip

import (
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"strings"

	"github.com/ip2location/ip2location-go/v9"
	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

// OpenFile opens a database by extension: .mmdb (GeoLite2, DB-IP),
// .bin (IP2Location), or .xdb (ip2region). An .mmdb whose family cannot be
// told from its metadata gets a neutral weight.
func OpenFile(path string) (Kind, Database, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mmdb":
		kind, err := MMDBKind(path)
		if err != nil {
			return "", nil, err
		}
		db, err := OpenMMDB(path)
		return kind, db, err
	case ".bin":
		db, err := OpenBIN(path)
		return IP2Location, db, err
	case ".xdb":
		db, err := OpenXDB(path)
		return IP2Region, db, err
	}
	return "", nil, fmt.Errorf("unknown GeoIP database type %q; use .mmdb, .bin, or .xdb", filepath.Ext(path))
}

type bin struct{ db *ip2location.DB }

// OpenBIN opens an IP2Location BIN database such as DB11 LITE. The IPv6
// edition also answers IPv4 addresses.
func OpenBIN(path string) (Database, error) {
	db, err := ip2location.OpenDB(path)
	if err != nil {
		return nil, err
	}
	// The library reports bad files through record text, so probe once.
	if _, err := db.Get_country_short("8.8.8.8"); err != nil {
		db.Close()
		return nil, err
	}
	return bin{db}, nil
}

func (b bin) Close() error { b.db.Close(); return nil }

func (b bin) Lookup(ip netip.Addr) (Answer, bool) {
	record, err := b.db.Get_all(ip.Unmap().String())
	if err != nil {
		return Answer{}, false
	}
	answer := clean(Answer{CountryCode: binField(record.Country_short), Region: binField(record.Region), City: binField(record.City)})
	return answer, answer.CountryCode != ""
}

// binField drops the messages the IP2Location library returns in place of
// values, such as fields missing from a smaller edition.
func binField(value string) string {
	for _, message := range []string{"This parameter is unavailable", "IPv6 address missing", "Invalid IP address", "Invalid database file", "Unsupported"} {
		if strings.HasPrefix(value, message) {
			return ""
		}
	}
	return value
}

type region struct {
	searcher *xdb.Searcher
	version  *xdb.Version
}

// OpenXDB loads an ip2region xdb file into memory, which makes the searcher
// safe for concurrent use. A file holds either IPv4 or IPv6 ranges.
func OpenXDB(path string) (Database, error) {
	if err := xdb.VerifyFromFile(path); err != nil {
		return nil, err
	}
	content, err := xdb.LoadContentFromFile(path)
	if err != nil {
		return nil, err
	}
	header, err := xdb.LoadHeaderFromBuff(content)
	if err != nil {
		return nil, err
	}
	version, err := xdb.VersionFromHeader(header)
	if err != nil {
		return nil, err
	}
	searcher, err := xdb.NewWithBuffer(version, content)
	if err != nil {
		return nil, err
	}
	return region{searcher, version}, nil
}

func (r region) Close() error { r.searcher.Close(); return nil }

func (r region) Lookup(ip netip.Addr) (Answer, bool) {
	ip = ip.Unmap()
	if ip.Is4() != (r.version.Id == xdb.IPv4VersionNo) {
		return Answer{}, false
	}
	text, err := r.searcher.Search(ip.String())
	if err != nil || text == "" {
		return Answer{}, false
	}
	answer, err := parseRegion(text)
	if err != nil {
		return Answer{}, false
	}
	answer = clean(answer)
	return answer, answer.CountryCode != ""
}

// parseRegion reads "Country|Province|City|ISP|ISO2". Hong Kong, Macau and
// Taiwan carry ISO code CN in ip2region and are mapped to their own codes.
// Files in the older "Country|Area|Province|City|ISP" layout have no ISO code;
// only their mainland China rows are used.
func parseRegion(text string) (Answer, error) {
	fields := strings.Split(text, "|")
	if len(fields) != 5 {
		return Answer{}, errors.New("unexpected ip2region record")
	}
	iso := strings.ToUpper(strings.TrimSpace(fields[4]))
	answer := Answer{CountryCode: iso, Region: fields[1], City: fields[2]}
	if !validCountry(iso) {
		if fields[0] != "中国" {
			return Answer{}, errors.New("ip2region record without a country code")
		}
		answer = Answer{CountryCode: "CN", Region: fields[2], City: fields[3]}
	}
	if answer.CountryCode == "CN" {
		for marker, code := range map[string]string{"香港": "HK", "澳门": "MO", "澳門": "MO", "台湾": "TW", "臺灣": "TW"} {
			if strings.Contains(answer.Region, marker) {
				answer.CountryCode = code
				answer.Region = ""
				if strings.Contains(answer.City, marker) {
					answer.City = ""
				}
				break
			}
		}
	}
	return answer, nil
}

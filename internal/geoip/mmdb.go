package geoip

import (
	"net/netip"
	"strings"

	"github.com/oschwald/maxminddb-golang/v2"
)

type mmdb struct{ reader *maxminddb.Reader }

// OpenMMDB opens a MaxMind DB format city database: GeoLite2 City, DB-IP
// City Lite, or the flat layout of the ip-location-db packages.
func OpenMMDB(path string) (Database, error) {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	return mmdb{reader}, nil
}

// MMDBKind guesses the family of a MaxMind DB file from its metadata.
func MMDBKind(path string) (Kind, error) {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	kind := strings.ToLower(reader.Metadata.DatabaseType + " " + reader.Metadata.Description["en"] + " " + path)
	switch {
	case strings.Contains(kind, "geolite"), strings.Contains(kind, "geoip2"):
		return GeoLite2, nil
	case strings.Contains(kind, "dbip"), strings.Contains(kind, "db-ip"):
		return DBIP, nil
	case strings.Contains(kind, "ip2location"):
		return IP2Location, nil
	}
	return "", nil
}

func (m mmdb) Close() error { return m.reader.Close() }

func (m mmdb) Lookup(ip netip.Addr) (Answer, bool) {
	var record struct {
		Country struct {
			ISOCode string `maxminddb:"iso_code"`
		} `maxminddb:"country"`
		Subdivisions []struct {
			Names map[string]string `maxminddb:"names"`
		} `maxminddb:"subdivisions"`
		City        any    `maxminddb:"city"`
		CountryCode string `maxminddb:"country_code"`
		State       string `maxminddb:"state1"`
		Location    struct {
			AccuracyRadius int `maxminddb:"accuracy_radius"`
		} `maxminddb:"location"`
	}
	result := m.reader.Lookup(ip)
	if !result.Found() || result.Decode(&record) != nil {
		return Answer{}, false
	}
	answer := Answer{CountryCode: record.Country.ISOCode, Region: record.State, RadiusKM: record.Location.AccuracyRadius}
	if answer.CountryCode == "" {
		answer.CountryCode = record.CountryCode
	}
	switch city := record.City.(type) {
	case string:
		answer.City = city
	case map[string]any:
		if names, ok := city["names"].(map[string]any); ok {
			answer.City, _ = names["en"].(string)
		}
	}
	if len(record.Subdivisions) > 0 && answer.Region == "" {
		answer.Region = record.Subdivisions[0].Names["en"]
	}
	answer = clean(answer)
	return answer, answer.CountryCode != ""
}

// clean bounds names and drops placeholders such as "-" or "0".
func clean(answer Answer) Answer {
	fix := func(value string) string {
		value = strings.TrimSpace(value)
		if value == "-" || value == "0" || strings.EqualFold(value, "unknown") {
			return ""
		}
		if len(value) > 128 {
			value = value[:128]
			for len(value) > 0 && !validUTF8Tail(value) {
				value = value[:len(value)-1]
			}
		}
		return value
	}
	answer.CountryCode = strings.ToUpper(fix(answer.CountryCode))
	if !validCountry(answer.CountryCode) {
		answer.CountryCode = ""
	}
	answer.Region, answer.City = fix(answer.Region), fix(answer.City)
	return answer
}

func validUTF8Tail(value string) bool {
	return strings.ToValidUTF8(value, "�") == value
}

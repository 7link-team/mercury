// Package geoip looks up client IP addresses in several geolocation databases,
// keeps them current, and returns the answer the databases support best.
package geoip

import (
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Answer is one database's view of an IP address.
type Answer struct {
	CountryCode string
	Region      string
	City        string
	// RadiusKM is the database's own accuracy estimate; zero when unknown.
	RadiusKM int
}

// Location is the chosen answer with the databases that support it.
type Location struct {
	CountryCode string
	Region      string
	City        string
	// Sources are the database families that agree on the country, most trusted first.
	Sources []string
	// Checked is the number of databases that answered.
	Checked int
}

// Database is an open geolocation database.
type Database interface {
	Lookup(netip.Addr) (Answer, bool)
	Close() error
}

// Kind identifies a database family and how much its answers are trusted.
type Kind string

const (
	GeoLite2    Kind = "geolite2"
	IP2Location Kind = "ip2location"
	DBIP        Kind = "dbip"
	IP2Region   Kind = "ip2region"
)

// weight is the trust given to a database for a country. Public accuracy
// reports for mainland China favor ip2region, then IP2Location; elsewhere,
// including Malaysia, GeoLite2 is closest at city level, then DB-IP. Files of
// an unknown family get a neutral weight.
func weight(kind Kind, country string) int {
	if country == "CN" {
		switch kind {
		case IP2Region:
			return 6
		case IP2Location:
			return 4
		case DBIP:
			return 3
		case GeoLite2:
			return 2
		}
		return 2
	}
	switch kind {
	case GeoLite2:
		return 5
	case DBIP:
		return 4
	case IP2Location:
		return 3
	case IP2Region:
		return 1
	}
	return 2
}

// wideRadiusKM is the accuracy radius beyond which a city named by only one
// database is not shown.
const wideRadiusKM = 100

type slot struct {
	name string
	kind Kind
	mu   sync.RWMutex
	db   Database
}

func (s *slot) lookup(ip netip.Addr) (Answer, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return Answer{}, false
	}
	return s.db.Lookup(ip)
}

// swap installs a database and closes the previous one after in-flight lookups finish.
func (s *slot) swap(db Database) error {
	s.mu.Lock()
	old := s.db
	s.db = db
	s.mu.Unlock()
	if old != nil {
		return old.Close()
	}
	return nil
}

// Resolver queries every loaded database and chooses the best-supported answer.
// It is safe for concurrent use while databases are replaced.
type Resolver struct {
	mu    sync.RWMutex
	slots []*slot
}

func (r *Resolver) slot(name string, kind Kind) *slot {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.slots {
		if s.name == name {
			return s
		}
	}
	s := &slot{name: name, kind: kind}
	r.slots = append(r.slots, s)
	return s
}

// Install adds or replaces the database with this name.
func (r *Resolver) Install(name string, kind Kind, db Database) error {
	return r.slot(name, kind).swap(db)
}

// Loaded reports whether a database with this name is in use.
func (r *Resolver) Loaded(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, s := range r.slots {
		if s.name == name {
			s.mu.RLock()
			defer s.mu.RUnlock()
			return s.db != nil
		}
	}
	return false
}

// Close closes every database.
func (r *Resolver) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var first error
	for _, s := range r.slots {
		if err := s.swap(nil); err != nil && first == nil {
			first = err
		}
	}
	return first
}

type vote struct {
	name   string
	kind   Kind
	answer Answer
}

// Locate chooses a location field by field. The country with the highest total
// weight wins. Among databases that agree on it, the region with the best
// weight plus agreement from other databases wins, then the city with the best
// score among answers consistent with that region. A place several databases
// name beats a place only one heavier database names, and a database that
// knows only the country does not hide the details another one knows.
func (r *Resolver) Locate(ip netip.Addr) (Location, bool) {
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return Location{}, false
	}
	r.mu.RLock()
	slots := append([]*slot(nil), r.slots...)
	r.mu.RUnlock()
	var votes []vote
	for _, s := range slots {
		if answer, found := s.lookup(ip); found && validCountry(answer.CountryCode) {
			answer.CountryCode = strings.ToUpper(answer.CountryCode)
			votes = append(votes, vote{s.name, s.kind, answer})
		}
	}
	return choose(votes)
}

func choose(votes []vote) (Location, bool) {
	if len(votes) == 0 {
		return Location{}, false
	}
	totals := map[string]int{}
	for _, v := range votes {
		totals[v.answer.CountryCode] += weight(v.kind, v.answer.CountryCode)
	}
	country, best := "", -1
	for _, v := range votes { // ties go to the database listed first
		if total := totals[v.answer.CountryCode]; total > best {
			country, best = v.answer.CountryCode, total
		}
	}
	var agreeing []vote
	for _, v := range votes {
		if v.answer.CountryCode == country {
			agreeing = append(agreeing, v)
		}
	}
	// Databases are listed by trust; equal trust keeps the configured order.
	sort.SliceStable(agreeing, func(i, j int) bool { return weight(agreeing[i].kind, country) > weight(agreeing[j].kind, country) })
	agreement := func(v vote, field func(Answer) string) int {
		count := 0
		for _, other := range agreeing {
			if other.name != v.name && same(field(v.answer), field(other.answer)) {
				count++
			}
		}
		return count
	}
	region := func(a Answer) string { return a.Region }
	city := func(a Answer) string { return a.City }
	location := Location{CountryCode: country, Checked: len(votes)}
	best = -1
	for _, v := range agreeing {
		if v.answer.Region == "" {
			continue
		}
		if score := weight(v.kind, country)*10 + agreement(v, region)*20; score > best {
			location.Region, best = v.answer.Region, score
		}
	}
	best = -1
	for _, v := range agreeing {
		if v.answer.City == "" || v.answer.Region != "" && location.Region != "" && !same(v.answer.Region, location.Region) {
			continue
		}
		agreed := agreement(v, city)
		if v.answer.RadiusKM > wideRadiusKM && agreed == 0 {
			continue
		}
		score := weight(v.kind, country)*10 + agreed*30
		if v.answer.Region != "" {
			score += 10
		}
		if score > best {
			location.City, best = v.answer.City, score
		}
	}
	for _, v := range agreeing {
		if !slices.Contains(location.Sources, string(v.kind)) {
			location.Sources = append(location.Sources, string(v.kind))
		}
	}
	return location, true
}

func validCountry(code string) bool {
	if len(code) != 2 {
		return false
	}
	for _, r := range code {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// same compares place names loosely: case, spacing, punctuation, and
// parenthesized detail such as "Kuala Lumpur (Kampung Attap)" are ignored.
func same(a, b string) bool {
	return a != "" && normalize(a) == normalize(b)
}

func normalize(name string) string {
	if i := strings.IndexAny(name, "(（"); i > 0 {
		name = name[:i]
	}
	name = strings.ToLower(name)
	for _, suffix := range []string{" city", " province", " state", "省", "市", "自治区", "特别行政区"} {
		name = strings.TrimSuffix(strings.TrimSpace(name), suffix)
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, name)
}

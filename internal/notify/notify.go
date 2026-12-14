// Package notify sends notifications to people over app push (APNs, PushKit,
// FCM) for IM and for the integrating platform, and keeps a record of every
// send, delivery, provider attempt and configuration change. It knows nothing
// about conversations: IM queues its deliveries here and answers, through
// IMCheck, whether a message is still unread or a call still ringing.
// See docs/notifications.md.
package notify

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"

	"sevenlink.im/pkg/guid"
)

var (
	ErrInvalid     = errors.New("invalid notification input")
	ErrNotFound    = errors.New("notification resource not found")
	ErrConflict    = errors.New("notification request conflicts with current state")
	ErrUnavailable = errors.New("notifications are not configured")
)

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)
var appPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// Outcome is what a provider made of one send.
type Outcome int

const (
	Accepted Outcome = iota
	Retry
	Rejected
	InvalidToken
)

// Result is one provider reply: its outcome, HTTP status and reason code.
type Result struct {
	Outcome Outcome
	Status  int
	Reason  string
}

// Message is what a provider renders for one device. IM messages carry a
// conversation and sequence, calls a call ID; business notifications carry
// text already chosen for the device's locale.
type Message struct {
	ConversationID guid.ID
	Sequence       int64
	CallID         guid.ID
	ExpiresAt      time.Time

	NotificationID guid.ID
	Category       string
	High           bool
	CollapseKey    string
	Title, Body    string
	LocKey         string
	LocArgs        []string
	Link           string
	Data           map[string]string
	Badge          *int
	Sound, Image   string
}

// Provider sends to one device token.
type Provider interface {
	Send(ctx context.Context, token string, message Message) Result
}

// App holds one app's providers; any of them may be nil.
type App struct {
	APNs, PushKit, FCM Provider
}

func (a App) provider(channel string) Provider {
	switch channel {
	case "apns":
		return a.APNs
	case "pushkit":
		return a.PushKit
	case "fcm":
		return a.FCM
	}
	return nil
}

// IMCheck reports why an IM delivery should no longer be sent ("" to send):
// the message was read, or the call stopped ringing.
type IMCheck func(ctx context.Context, tenant, actor, conversation guid.ID, sequence int64, call guid.ID) (string, error)

// IDSource issues business IDs.
type IDSource interface{ Next() (int64, error) }

// Service is safe for concurrent use once configured.
type Service struct {
	db      *sql.DB
	ids     IDSource
	apps    map[string]App
	imCheck IMCheck
	replica string
}

func New(db *sql.DB) *Service {
	host, _ := os.Hostname()
	if len(host) > 64 {
		host = host[:64]
	}
	return &Service{db: db, apps: map[string]App{}, replica: host}
}

// SetIDSource and the Configure methods are called before serving requests.
func (s *Service) SetIDSource(ids IDSource)      { s.ids = ids }
func (s *Service) SetIMCheck(check IMCheck)      { s.imCheck = check }
func (s *Service) Configure(apps map[string]App) { s.apps = apps }

// Enabled reports whether any app has a provider.
func (s *Service) Enabled() bool {
	for _, app := range s.apps {
		if app.APNs != nil || app.PushKit != nil || app.FCM != nil {
			return true
		}
	}
	return false
}

// HasApp reports whether an app is configured.
func (s *Service) HasApp(id string) bool {
	_, ok := s.apps[id]
	return ok
}

func (s *Service) nextID() (guid.ID, error) {
	if s.ids == nil {
		return 0, errors.New("business ID generator is unavailable")
	}
	id, err := s.ids.Next()
	return guid.ID(id), err
}

// channels lists the configured (app, channel) pairs a delivery may use.
func (s *Service) channels(allowed ...string) [][2]string {
	var pairs [][2]string
	for id, app := range s.apps {
		for _, channel := range allowed {
			if app.provider(channel) != nil {
				pairs = append(pairs, [2]string{id, channel})
			}
		}
	}
	return pairs
}

// pairFilter renders "(app, platform) IN (...)" for the configured pairs.
func pairFilter(column string, pairs [][2]string) (string, []any) {
	if len(pairs) == 0 {
		return "FALSE", nil
	}
	var b strings.Builder
	args := make([]any, 0, 2*len(pairs))
	b.WriteString("(" + column + ".app_id, " + column + ".platform) IN (")
	for i, pair := range pairs {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(?, ?)")
		args = append(args, pair[0], pair[1])
	}
	b.WriteString(")")
	return b.String(), args
}

// Origin says who made a change, for the audit trail.
type Origin struct {
	Source    string // platform, user, console, worker
	By        guid.ID
	Assertion []byte // digest of a platform assertion ID
	ClientIP  netip.Addr
}

func (o Origin) ip() any {
	if !o.ClientIP.IsValid() {
		return nil
	}
	return o.ClientIP.Unmap().AsSlice()
}

func (o Origin) assertion() any {
	if len(o.Assertion) == 0 {
		return nil
	}
	return o.Assertion
}

// hint keeps the last four characters of a token or address, or nothing
// when that would reveal most of it.
func hint(value string) string {
	if len(value) < 12 {
		return ""
	}
	return value[len(value)-4:]
}

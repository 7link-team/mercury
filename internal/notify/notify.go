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
	"sync"
	"sync/atomic"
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

// Result is one provider reply: its outcome, HTTP status and reason code,
// and for SMS, email and WhatsApp the provider's message ID and SMS parts.
type Result struct {
	Outcome   Outcome
	Status    int
	Reason    string
	MessageID string
	Segments  int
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
	Marketing      bool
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

// Service is safe for concurrent use once configured. Its providers can be
// replaced while it runs (ApplyConfig).
type Service struct {
	db      *sql.DB
	ids     IDSource
	imCheck IMCheck
	replica string

	active      atomic.Pointer[providers]
	swapMu      sync.Mutex
	unsubscribe atomic.Pointer[unsubscribeKey]
	limit       atomic.Pointer[Limits]
}

// callbackKeys authenticate provider reports and sign unsubscribe links.
type callbackKeys struct {
	sms, email     string
	whatsAppSecret string
	whatsAppVerify string
	publicURL      string
	unsubscribe    []byte
}

// Channels configures SMS, email and WhatsApp directly instead of through
// LoadConfig, for tests and embedding. SMS maps provider names to senders
// and Routes dialing prefixes ("60", "*") to provider names; SMSTypes and
// SMSKeys give a provider its type (aliyun, onewaysms) and report URL key.
type Channels struct {
	SMS                            map[string]Sender
	SMSTypes, SMSKeys              map[string]string
	Routes                         map[string]string
	Email, WhatsApp                Sender
	SMSKey, EmailKey               string
	WhatsAppSecret, WhatsAppVerify string
	PublicURL                      string
	UnsubscribeKey                 []byte
}

func (s *Service) ConfigureChannels(c Channels) {
	sms := map[string]smsProvider{}
	for name, sender := range c.SMS {
		kind := c.SMSTypes[name]
		if kind == "" {
			kind = "custom"
		}
		sms[name] = smsProvider{kind: kind, sender: sender, key: c.SMSKeys[name]}
	}
	s.edit(func(p *providers) {
		p.sms, p.smsRoutes, p.email, p.whatsapp = sms, c.Routes, c.Email, c.WhatsApp
		p.keys = callbackKeys{sms: c.SMSKey, email: c.EmailKey, whatsAppSecret: c.WhatsAppSecret, whatsAppVerify: c.WhatsAppVerify,
			publicURL: strings.TrimSuffix(c.PublicURL, "/"), unsubscribe: c.UnsubscribeKey}
	})
}

// Limits caps sends to one address.
type Limits struct {
	AddressHourly int // SMS, email or WhatsApp messages to one address per hour, across organizations
}

var DefaultLimits = Limits{AddressHourly: 10}

// SetLimits replaces the limits; zero values keep the defaults.
func (s *Service) SetLimits(l Limits) {
	if l.AddressHourly <= 0 {
		l.AddressHourly = DefaultLimits.AddressHourly
	}
	s.limit.Store(&l)
}

func (s *Service) limits() Limits {
	if l := s.limit.Load(); l != nil {
		return *l
	}
	return DefaultLimits
}

func New(db *sql.DB) *Service {
	host, _ := os.Hostname()
	if len(host) > 64 {
		host = host[:64]
	}
	return &Service{db: db, replica: host}
}

// SetIDSource and SetIMCheck are called before serving requests; Configure
// may also replace the apps later.
func (s *Service) SetIDSource(ids IDSource) { s.ids = ids }
func (s *Service) SetIMCheck(check IMCheck) { s.imCheck = check }
func (s *Service) Configure(apps map[string]App) {
	s.edit(func(p *providers) { p.apps = apps })
}

// Enabled reports whether any app has a provider.
func (s *Service) Enabled() bool { return s.current().enabled() }

func (p *providers) enabled() bool {
	for _, app := range p.apps {
		if app.APNs != nil || app.PushKit != nil || app.FCM != nil {
			return true
		}
	}
	return false
}

// HasApp reports whether an app is configured.
func (s *Service) HasApp(id string) bool {
	_, ok := s.current().apps[id]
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
	for id, app := range s.current().apps {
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
	Reason    string // why an operator made a console change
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

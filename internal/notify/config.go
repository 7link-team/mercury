package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"sevenlink.im/pkg/guid"
)

// Configuration kinds: each item of the notification configuration is one
// document of a kind and a name, whether it comes from IM_PUSH_CONFIG or from
// the console (docs/provider-config.md).
const (
	KindPushApp   = "push_app"   // name: the app ID; document: {apns, fcm}
	KindSMS       = "sms"        // name: the provider name; document: one SMS provider
	KindSMSRoutes = "sms_routes" // name: default; document: {routes, callback_key (legacy, shared)}
	KindEmail     = "email"      // name: default; document: the mail gateway
	KindWhatsApp  = "whatsapp"   // name: default; document: the WhatsApp Cloud API account
)

// Kinds lists the configuration kinds of notification providers.
var Kinds = []string{KindPushApp, KindSMS, KindSMSRoutes, KindEmail, KindWhatsApp}

// ItemKey names one configuration item.
type ItemKey struct{ Kind, Name string }

// Items are configuration documents by kind and name.
type Items map[ItemKey]json.RawMessage

// Secrets lists the secret fields of a kind; a dot separates a nested field.
func Secrets(kind string) []string {
	switch kind {
	case KindPushApp:
		return []string{"apns.key", "fcm.credentials"}
	case KindSMS:
		return []string{"access_key_secret", "password", "callback_key"}
	case KindSMSRoutes:
		return []string{"callback_key"}
	case KindEmail:
		return []string{"token", "callback_key"}
	case KindWhatsApp:
		return []string{"access_token", "app_secret", "verify_token"}
	}
	return nil
}

// Singleton reports whether a kind has one item only, named "default".
func Singleton(kind string) bool {
	return kind == KindSMSRoutes || kind == KindEmail || kind == KindWhatsApp
}

type smsRoutesConfig struct {
	Routes      map[string]string `json:"routes"`
	CallbackKey string            `json:"callback_key,omitempty"`
}

// providers is one immutable set of message providers. It is replaced
// whole: a delivery keeps the set it loaded until it finishes.
type providers struct {
	apps      map[string]App
	sms       map[string]smsProvider
	smsRoutes map[string]string
	email     Sender
	whatsapp  Sender
	keys      callbackKeys
	stop      func() // ends background work such as FCM token refreshes
}

// stopGrace is how long a replaced set keeps working for deliveries that
// loaded it; every provider call has a shorter timeout.
const stopGrace = time.Minute

func (s *Service) current() *providers {
	if p := s.active.Load(); p != nil {
		return p
	}
	return &providers{apps: map[string]App{}}
}

// edit replaces the providers with a changed copy, for the Configure seams.
func (s *Service) edit(change func(*providers)) {
	s.swapMu.Lock()
	defer s.swapMu.Unlock()
	next := *s.current()
	change(&next)
	s.active.Store(&next)
}

// ApplyConfig builds providers from configuration items and swaps them in; the
// previous ones stop after a grace period. Nothing changes on an error.
func (s *Service) ApplyConfig(items Items) error {
	next, err := build(items)
	if err != nil {
		return err
	}
	s.swapMu.Lock()
	old := s.active.Swap(next)
	s.swapMu.Unlock()
	if old != nil && old.stop != nil {
		time.AfterFunc(stopGrace, old.stop)
	}
	return nil
}

// CheckItems validates configuration items as ApplyConfig would, without applying them.
func CheckItems(items Items) error {
	p, err := build(items)
	if p != nil {
		p.stop()
	}
	return err
}

// LoadConfig reads IM_PUSH_CONFIG and applies it; see DecodeConfig.
func (s *Service) LoadConfig(_ context.Context, source io.Reader) error {
	items, err := DecodeConfig(source)
	if err != nil {
		return err
	}
	return s.ApplyConfig(items)
}

// DecodeConfig reads IM_PUSH_CONFIG: {"apps": {"<id>": {"apns": …, "fcm": …}},
// "sms": …, "email": …, "whatsapp": …}, or the earlier single-app document
// {"apns": …, "fcm": …}, which becomes the app "default". It returns the
// document as configuration items after checking them.
func DecodeConfig(source io.Reader) (Items, error) {
	var document struct {
		Apps     map[string]appConfig `json:"apps"`
		SMS      *smsConfig           `json:"sms"`
		Email    *emailConfig         `json:"email"`
		WhatsApp *whatsAppConfig      `json:"whatsapp"`
		appConfig
	}
	decoder := json.NewDecoder(io.LimitReader(source, 65536))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, errors.New("expected one push configuration document")
	}
	configs := document.Apps
	switch {
	case configs != nil && (document.APNS != nil || document.FCM != nil):
		return nil, errors.New("push configuration mixes apps with a top-level apns or fcm")
	case configs == nil:
		configs = map[string]appConfig{"default": document.appConfig}
	case len(configs) == 0 || len(configs) > 32:
		return nil, errors.New("push configuration needs 1 to 32 apps")
	}
	items := Items{}
	add := func(kind, name string, value any) {
		raw, _ := json.Marshal(value)
		items[ItemKey{kind, name}] = raw
	}
	for id, config := range configs {
		add(KindPushApp, id, config)
	}
	if document.SMS != nil {
		for name, provider := range document.SMS.Providers {
			add(KindSMS, name, provider)
		}
		add(KindSMSRoutes, "default", smsRoutesConfig{Routes: nonNilRoutes(document.SMS.Routes), CallbackKey: document.SMS.CallbackKey})
	}
	if document.Email != nil {
		add(KindEmail, "default", document.Email)
	}
	if document.WhatsApp != nil {
		add(KindWhatsApp, "default", document.WhatsApp)
	}
	if err := CheckItems(items); err != nil {
		return nil, err
	}
	return items, nil
}

func nonNilRoutes(routes map[string]string) map[string]string {
	if routes == nil {
		return map[string]string{}
	}
	return routes
}

// decodeItem reads one document, refusing fields the kind does not have.
func decodeItem(raw json.RawMessage, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("expected one document")
	}
	return nil
}

func checkName(key ItemKey) error {
	if !slices.Contains(Kinds, key.Kind) {
		return fmt.Errorf("unknown configuration kind %q", key.Kind)
	}
	if Singleton(key.Kind) && key.Name != "default" {
		return fmt.Errorf("%s has one item, named default", key.Kind)
	}
	if !appPattern.MatchString(key.Name) {
		return fmt.Errorf("invalid %s name %q", key.Kind, key.Name)
	}
	return nil
}

// ConsoleItem checks what only a console document must not do: name a file
// on the server. Key files are uploaded as content instead.
func ConsoleItem(key ItemKey, document json.RawMessage) error {
	if err := checkName(key); err != nil {
		return err
	}
	if key.Kind != KindPushApp {
		return nil
	}
	var config appConfig
	if err := decodeItem(document, &config); err != nil {
		return err
	}
	if (config.APNS != nil && config.APNS.KeyFile != "") || (config.FCM != nil && config.FCM.CredentialsFile != "") {
		return errors.New("console documents carry key content (key, credentials), not file paths")
	}
	return nil
}

// build turns items into providers with the same checks for file and
// console documents.
func build(items Items) (*providers, error) {
	background, cancel := context.WithCancel(context.Background())
	pushClient := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	messaging := httpClient()
	p := &providers{apps: map[string]App{}, stop: func() {
		cancel()
		pushClient.CloseIdleConnections()
		messaging.CloseIdleConnections()
	}}
	fail := func(err error) (*providers, error) {
		p.stop()
		return nil, err
	}
	keys := make([]ItemKey, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b ItemKey) int { return strings.Compare(a.Kind+"/"+a.Name, b.Kind+"/"+b.Name) })
	sms := &smsConfig{Providers: map[string]smsProviderConfig{}}
	var routes *smsRoutesConfig
	for _, key := range keys {
		raw := items[key]
		if err := checkName(key); err != nil {
			return fail(err)
		}
		switch key.Kind {
		case KindPushApp:
			if len(p.apps) == 32 {
				return fail(errors.New("push configuration needs 1 to 32 apps"))
			}
			var config appConfig
			if err := decodeItem(raw, &config); err != nil {
				return fail(fmt.Errorf("push app %s: %w", key.Name, err))
			}
			app, err := loadApp(background, pushClient, config)
			if err != nil {
				return fail(fmt.Errorf("push app %s: %w", key.Name, err))
			}
			p.apps[key.Name] = app
		case KindSMS:
			var config smsProviderConfig
			if err := decodeItem(raw, &config); err != nil {
				return fail(fmt.Errorf("sms provider %s: %w", key.Name, err))
			}
			if _, err := loadSMSProvider(key.Name, config, messaging); err != nil {
				return fail(err)
			}
			sms.Providers[key.Name] = config
		case KindSMSRoutes:
			routes = &smsRoutesConfig{}
			if err := decodeItem(raw, routes); err != nil {
				return fail(fmt.Errorf("sms routes: %w", err))
			}
		case KindEmail:
			var config emailConfig
			if err := decodeItem(raw, &config); err != nil {
				return fail(fmt.Errorf("email: %w", err))
			}
			gateway, err := loadEmail(&config, messaging)
			if err != nil {
				return fail(err)
			}
			p.email, p.keys.email, p.keys.publicURL = gateway, config.CallbackKey, strings.TrimSuffix(config.PublicURL, "/")
			mac := hmac.New(sha256.New, []byte(config.Token))
			mac.Write([]byte("notify unsubscribe"))
			p.keys.unsubscribe = mac.Sum(nil)
		case KindWhatsApp:
			var config whatsAppConfig
			if err := decodeItem(raw, &config); err != nil {
				return fail(fmt.Errorf("whatsapp: %w", err))
			}
			sender, err := loadWhatsApp(&config, messaging)
			if err != nil {
				return fail(err)
			}
			p.whatsapp, p.keys.whatsAppSecret, p.keys.whatsAppVerify = sender, config.AppSecret, config.VerifyToken
		}
	}
	// SMS sends once routes exist; providers saved before them wait.
	if routes != nil {
		sms.Routes, sms.CallbackKey = routes.Routes, routes.CallbackKey
		providers, table, err := loadSMS(sms, messaging)
		if err != nil {
			return fail(err)
		}
		p.sms, p.smsRoutes, p.keys.sms = providers, table, sms.CallbackKey
	}
	return p, nil
}

// ---- unsubscribe key ----

// legacyUnsubscribe is how long links signed with the key derived from the
// email gateway token stay valid after a random key replaces it.
const legacyUnsubscribe = 90 * 24 * time.Hour

type unsubscribeKey struct {
	key   []byte
	since time.Time
}

// SetUnsubscribeKey signs unsubscribe links with a random key stored apart
// from the email gateway, created at since. Links signed with the key derived
// from the gateway token are still accepted for 90 days after since.
func (s *Service) SetUnsubscribeKey(key []byte, since time.Time) {
	s.unsubscribe.Store(&unsubscribeKey{key: key, since: since})
}

func (s *Service) unsubscribeSigner() []byte {
	if k := s.unsubscribe.Load(); k != nil {
		return k.key
	}
	return s.current().keys.unsubscribe
}

func (s *Service) unsubscribeVerifiers(now time.Time) [][]byte {
	legacy := s.current().keys.unsubscribe
	var keys [][]byte
	k := s.unsubscribe.Load()
	if k != nil {
		keys = append(keys, k.key)
	}
	if len(legacy) > 0 && (k == nil || now.Before(k.since.Add(legacyUnsubscribe))) {
		keys = append(keys, legacy)
	}
	return keys
}

// ---- testing an item ----

// Probe is the target of a provider test.
type Probe struct {
	Channel  string // push: apns, pushkit or fcm
	To       string // device token, E.164 number or email address
	Subject  string
	Text     string
	Template string // the provider's template: Aliyun template code or WhatsApp template name
	Locale   string
	Params   map[string]string
}

// String names an outcome for people.
func (o Outcome) String() string {
	switch o {
	case Accepted:
		return "accepted"
	case Retry:
		return "retry"
	case InvalidToken:
		return "invalid_endpoint"
	}
	return "rejected"
}

// TestItem sends one test message with the item key of items, which hold
// every item in effect with the one under test. Nothing is recorded here.
func TestItem(ctx context.Context, key ItemKey, items Items, probe Probe) (Result, error) {
	p, err := build(items)
	if err != nil {
		return Result{}, err
	}
	defer p.stop()
	text := probe.Text
	if text == "" {
		text = "Test message"
	}
	phone := func() (string, error) {
		number, ok := NormalizePhone(probe.To)
		if !ok {
			return "", fmt.Errorf("%w: an E.164 phone number is required", ErrInvalid)
		}
		return number, nil
	}
	envelope := Envelope{Text: text, Template: probe.Template, Params: probe.Params, Locale: probe.Locale}
	for name := range probe.Params {
		envelope.Order = append(envelope.Order, name)
	}
	slices.Sort(envelope.Order)
	switch key.Kind {
	case KindPushApp:
		token, err := NormalizeToken(probe.Channel, probe.To)
		if err != nil {
			return Result{}, fmt.Errorf("%w: a device token for apns, pushkit or fcm is required", ErrInvalid)
		}
		provider := p.apps[key.Name].provider(probe.Channel)
		if provider == nil {
			return Result{}, fmt.Errorf("%w: the app has no %s provider", ErrInvalid, probe.Channel)
		}
		var id [8]byte
		_, _ = rand.Read(id[:])
		message := Message{NotificationID: guid.ID(binary.BigEndian.Uint64(id[:]) >> 1), Category: "integration.test",
			Title: "Test", Body: text, ExpiresAt: time.Now().Add(10 * time.Minute)}
		return provider.Send(ctx, token, message), nil
	case KindSMS, KindSMSRoutes:
		number, err := phone()
		if err != nil {
			return Result{}, err
		}
		envelope.To = number
		name := key.Name
		if key.Kind == KindSMSRoutes {
			if p.smsRoutes == nil {
				return Result{}, fmt.Errorf("%w: sms routes are not complete", ErrInvalid)
			}
			if name, _ = p.route(number); name == "" {
				return Result{}, fmt.Errorf("%w: no route for this number", ErrInvalid)
			}
		}
		var config smsProviderConfig
		if err := decodeItem(items[ItemKey{KindSMS, name}], &config); err != nil {
			return Result{}, err
		}
		provider, err := loadSMSProvider(name, config, httpClient())
		if err != nil {
			return Result{}, err
		}
		return provider.sender.Send(ctx, envelope), nil
	case KindWhatsApp:
		number, err := phone()
		if err != nil {
			return Result{}, err
		}
		if p.whatsapp == nil {
			return Result{}, fmt.Errorf("%w: whatsapp is not configured", ErrInvalid)
		}
		envelope.To = number
		return p.whatsapp.Send(ctx, envelope), nil
	case KindEmail:
		address, ok := NormalizeEmail(probe.To)
		if !ok {
			return Result{}, fmt.Errorf("%w: an email address is required", ErrInvalid)
		}
		if p.email == nil {
			return Result{}, fmt.Errorf("%w: email is not configured", ErrInvalid)
		}
		envelope.To, envelope.Subject = address, probe.Subject
		if envelope.Subject == "" {
			envelope.Subject = "Test message"
		}
		return p.email.Send(ctx, envelope), nil
	}
	return Result{}, fmt.Errorf("%w: unknown kind", ErrInvalid)
}

// keyContent reads an uploaded key: PEM or JSON text as it is, else base64.
func keyContent(text string) []byte {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "-----BEGIN") || strings.HasPrefix(trimmed, "{") {
		return []byte(text)
	}
	if raw, err := base64.StdEncoding.DecodeString(trimmed); err == nil {
		return raw
	}
	return []byte(text)
}

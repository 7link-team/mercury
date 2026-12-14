package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Envelope is one SMS, email or WhatsApp message, already rendered for its
// recipient.
type Envelope struct {
	Delivery    int64
	To          string // E.164 phone or email address
	Locale      string
	Subject     string
	Text, HTML  string
	Template    string            // the provider's own template, such as an Aliyun template code
	Params      map[string]string // template variables by name
	Order       []string          // variable names in template order
	Unsubscribe string            // one-click unsubscribe URL
}

// Sender sends one Envelope. Accepted results carry the provider's message
// ID, which delivery reports refer to.
type Sender interface {
	Send(ctx context.Context, e Envelope) Result
}

// smsProvider is a configured SMS provider and how it is addressed.
type smsProvider struct {
	kind   string // aliyun, onewaysms
	sender Sender
	key    string // its own report URL key; empty when only the shared sms.callback_key applies
}

// route picks the SMS provider for a number by its longest matching dialing
// prefix, or "*", and returns the provider name and the matched prefix.
func (s *Service) route(phone string) (string, string) { return s.current().route(phone) }

func (p *providers) route(phone string) (string, string) {
	digits := strings.TrimPrefix(phone, "+")
	best := ""
	for prefix := range p.smsRoutes {
		if prefix != "*" && strings.HasPrefix(digits, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best != "" {
		return p.smsRoutes[best], best
	}
	return p.smsRoutes["*"], ""
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var codeCleaner = regexp.MustCompile(`[^A-Za-z0-9._:-]+`)

// reasonCode turns a provider's error code into a stored reason.
func reasonCode(prefix, code string) string {
	code = codeCleaner.ReplaceAllString(code, "_")
	if len(prefix)+len(code) > 64 {
		code = code[:64-len(prefix)]
	}
	return prefix + code
}

func readBody(response *http.Response) []byte {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 65536))
	response.Body.Close()
	return body
}

// transport classifies a failed or non-2xx call that has no provider verdict.
func transport(status int, err error) Result {
	switch {
	case err != nil:
		return Result{Outcome: Retry, Reason: "network"}
	case status == http.StatusTooManyRequests || status == http.StatusRequestTimeout || status >= 500:
		return Result{Outcome: Retry, Status: status, Reason: "http_" + strconv.Itoa(status)}
	default:
		return Result{Outcome: Rejected, Status: status, Reason: "http_" + strconv.Itoa(status)}
	}
}

// ---- Aliyun SMS (dysmsapi SendSms, signature V3) ----

type aliyunSMS struct {
	client           *http.Client
	endpoint         string
	keyID, keySecret string
	signName         string
	now              func() time.Time
}

func aliyunEscape(value string) string {
	return strings.NewReplacer("+", "%20", "*", "%2A", "%7E", "~").Replace(url.QueryEscape(value))
}

func (p *aliyunSMS) Send(ctx context.Context, e Envelope) Result {
	if e.Template == "" {
		return Result{Outcome: Rejected, Reason: "template_unmapped"}
	}
	phone := strings.TrimPrefix(e.To, "+")
	if strings.HasPrefix(phone, "86") {
		phone = phone[2:] // mainland numbers go without the country code
	}
	params, _ := json.Marshal(e.Params)
	query := map[string]string{"PhoneNumbers": phone, "SignName": p.signName, "TemplateCode": e.Template,
		"TemplateParam": string(params), "OutId": strconv.FormatInt(e.Delivery, 10)}
	request, err := p.request(ctx, "SendSms", query)
	if err != nil {
		return Result{Outcome: Rejected, Reason: "request"}
	}
	response, err := p.client.Do(request)
	if err != nil {
		return transport(0, err)
	}
	body := readBody(response)
	var reply struct{ Code, Message, BizId, RequestId string }
	if json.Unmarshal(body, &reply) != nil || reply.Code == "" {
		return transport(response.StatusCode, nil)
	}
	return aliyunResult(response.StatusCode, reply.Code, reply.BizId)
}

func aliyunResult(status int, code, bizID string) Result {
	switch {
	case code == "OK":
		return Result{Outcome: Accepted, Status: status, MessageID: bizID}
	case code == "isv.MOBILE_NUMBER_ILLEGAL" || code == "isv.MOBILE_COUNT_OVER_LIMIT":
		return Result{Outcome: InvalidToken, Status: status, Reason: reasonCode("aliyun:", code)}
	case strings.HasPrefix(code, "Throttling") || code == "isp.SYSTEM_ERROR" || status >= 500:
		return Result{Outcome: Retry, Status: status, Reason: reasonCode("aliyun:", code)}
	default:
		return Result{Outcome: Rejected, Status: status, Reason: reasonCode("aliyun:", code)}
	}
}

// request signs an RPC call with ACS3-HMAC-SHA256.
func (p *aliyunSMS) request(ctx context.Context, action string, params map[string]string) (*http.Request, error) {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	pairs := make([]string, len(keys))
	for i, key := range keys {
		pairs[i] = aliyunEscape(key) + "=" + aliyunEscape(params[key])
	}
	query := strings.Join(pairs, "&")
	endpoint, err := url.Parse(p.endpoint)
	if err != nil {
		return nil, err
	}
	emptyHash := sha256.Sum256(nil)
	headers := map[string]string{
		"host":                  endpoint.Host,
		"x-acs-action":          action,
		"x-acs-version":         "2017-05-25",
		"x-acs-date":            p.now().UTC().Format("2006-01-02T15:04:05Z"),
		"x-acs-signature-nonce": strings.ToLower(rand.Text()),
		"x-acs-content-sha256":  hex.EncodeToString(emptyHash[:]),
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	slices.Sort(names)
	var canonical strings.Builder
	for _, name := range names {
		canonical.WriteString(name + ":" + strings.TrimSpace(headers[name]) + "\n")
	}
	signed := strings.Join(names, ";")
	canonicalRequest := "POST\n/\n" + query + "\n" + canonical.String() + "\n" + signed + "\n" + headers["x-acs-content-sha256"]
	digest := sha256.Sum256([]byte(canonicalRequest))
	mac := hmac.New(sha256.New, []byte(p.keySecret))
	mac.Write([]byte("ACS3-HMAC-SHA256\n" + hex.EncodeToString(digest[:])))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(p.endpoint, "/")+"/?"+query, nil)
	if err != nil {
		return nil, err
	}
	for name, value := range headers {
		if name != "host" {
			request.Header.Set(name, value)
		}
	}
	request.Header.Set("Authorization", "ACS3-HMAC-SHA256 Credential="+p.keyID+",SignedHeaders="+signed+
		",Signature="+hex.EncodeToString(mac.Sum(nil)))
	return request, nil
}

// ---- OneWaySMS (api.aspx) ----

type onewaySMS struct {
	client             *http.Client
	endpoint           string
	username, password string
	senderID           string
	prefix             string
}

// gsmText reports whether text can go as plain (language type 1).
func gsmText(text string) bool {
	for _, r := range text {
		if (r < 32 || r > 126) && r != '\n' && r != '\r' {
			return false
		}
	}
	return true
}

// segments counts the SMS parts a text takes.
func segments(text string) int {
	if gsmText(text) {
		if n := len(text); n > 160 {
			return (n + 152) / 153
		}
		return 1
	}
	n := len(utf16.Encode([]rune(text)))
	if n > 70 {
		return (n + 66) / 67
	}
	return 1
}

func (p *onewaySMS) Send(ctx context.Context, e Envelope) Result {
	text := p.prefix + e.Text
	language, message := "1", text
	if !gsmText(text) {
		var hexText strings.Builder
		for _, unit := range utf16.Encode([]rune(text)) {
			fmt.Fprintf(&hexText, "%04X", unit)
		}
		language, message = "2", hexText.String()
	}
	query := url.Values{"apiusername": {p.username}, "apipassword": {p.password}, "mobileno": {strings.TrimPrefix(e.To, "+")},
		"senderid": {p.senderID}, "languagetype": {language}, "message": {message}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return Result{Outcome: Rejected, Reason: "request"}
	}
	response, err := p.client.Do(request)
	if err != nil {
		return transport(0, err)
	}
	body := strings.TrimSpace(string(readBody(response)))
	if response.StatusCode/100 != 2 {
		return transport(response.StatusCode, nil)
	}
	return onewayResult(response.StatusCode, body, segments(text))
}

func onewayResult(status int, body string, parts int) Result {
	code, err := strconv.ParseInt(body, 10, 64)
	switch {
	case err != nil:
		return Result{Outcome: Retry, Status: status, Reason: "oneway:unreadable"}
	case code > 0:
		return Result{Outcome: Accepted, Status: status, MessageID: body, Segments: parts}
	case code == -300:
		return Result{Outcome: InvalidToken, Status: status, Reason: "oneway:-300"}
	default:
		// -100 credentials, -200 sender ID, -400 language, -500 characters, -600 credit
		return Result{Outcome: Rejected, Status: status, Reason: "oneway:" + body}
	}
}

// ---- Email through the HTTP mail gateway ----

type emailGateway struct {
	client    *http.Client
	url       string
	token     string
	from      string
	messageID string // domain for Message-ID
}

func (p *emailGateway) Send(ctx context.Context, e Envelope) Result {
	id := "<n" + strconv.FormatInt(e.Delivery, 10) + "." + strings.ToLower(rand.Text()[:10]) + "@" + p.messageID + ">"
	mail := map[string]string{"mailbox": p.from, "to": e.To, "subject": e.Subject, "text": e.Text, "message_id": id}
	if e.HTML != "" {
		mail["html"] = e.HTML
	}
	if e.Unsubscribe != "" {
		mail["list_unsubscribe"] = e.Unsubscribe
	}
	raw, err := json.Marshal(mail)
	if err != nil {
		return Result{Outcome: Rejected, Reason: "request"}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(raw))
	if err != nil {
		return Result{Outcome: Rejected, Reason: "request"}
	}
	request.Header.Set("Authorization", "Bearer "+p.token)
	request.Header.Set("Idempotency-Key", id)
	request.Header.Set("Content-Type", "application/json")
	response, err := p.client.Do(request)
	if err != nil {
		return transport(0, err)
	}
	readBody(response)
	if response.StatusCode/100 == 2 {
		return Result{Outcome: Accepted, Status: response.StatusCode, MessageID: id}
	}
	return transport(response.StatusCode, nil)
}

// ---- WhatsApp Cloud API (template messages) ----

type whatsApp struct {
	client   *http.Client
	endpoint string // https://graph.facebook.com/v21.0/<phone number id>/messages
	token    string
}

func (p *whatsApp) Send(ctx context.Context, e Envelope) Result {
	if e.Template == "" {
		return Result{Outcome: Rejected, Reason: "template_unmapped"}
	}
	language := strings.ReplaceAll(e.Locale, "-", "_")
	if language == "" || language == "*" {
		language = "en_US"
	}
	parameters := make([]map[string]string, 0, len(e.Order))
	for _, name := range e.Order {
		parameters = append(parameters, map[string]string{"type": "text", "text": e.Params[name]})
	}
	template := map[string]any{"name": e.Template, "language": map[string]string{"code": language}}
	if len(parameters) > 0 {
		template["components"] = []map[string]any{{"type": "body", "parameters": parameters}}
	}
	raw, err := json.Marshal(map[string]any{"messaging_product": "whatsapp", "recipient_type": "individual",
		"to": strings.TrimPrefix(e.To, "+"), "type": "template", "template": template})
	if err != nil {
		return Result{Outcome: Rejected, Reason: "request"}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(raw))
	if err != nil {
		return Result{Outcome: Rejected, Reason: "request"}
	}
	request.Header.Set("Authorization", "Bearer "+p.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := p.client.Do(request)
	if err != nil {
		return transport(0, err)
	}
	return whatsAppResult(response.StatusCode, readBody(response))
}

func whatsAppResult(status int, body []byte) Result {
	var reply struct {
		Messages []struct{ ID string } `json:"messages"`
		Error    struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &reply)
	switch {
	case status/100 == 2 && len(reply.Messages) > 0 && len(reply.Messages[0].ID) <= 128:
		return Result{Outcome: Accepted, Status: status, MessageID: reply.Messages[0].ID}
	case reply.Error.Code == 4 || reply.Error.Code == 80007 || reply.Error.Code == 130429 || reply.Error.Code == 131056:
		return Result{Outcome: Retry, Status: status, Reason: "whatsapp:" + strconv.Itoa(reply.Error.Code)}
	case reply.Error.Code == 131026 || reply.Error.Code == 131030:
		return Result{Outcome: InvalidToken, Status: status, Reason: "whatsapp:" + strconv.Itoa(reply.Error.Code)}
	case reply.Error.Code != 0:
		return Result{Outcome: Rejected, Status: status, Reason: "whatsapp:" + strconv.Itoa(reply.Error.Code)}
	}
	return transport(status, nil)
}

// ---- configuration ----

type smsProviderConfig struct {
	Type            string `json:"type"`
	Endpoint        string `json:"endpoint,omitempty"`
	AccessKeyID     string `json:"access_key_id,omitempty"`
	AccessKeySecret string `json:"access_key_secret,omitempty"`
	SignName        string `json:"sign_name,omitempty"`
	Username        string `json:"username,omitempty"`
	Password        string `json:"password,omitempty"`
	SenderID        string `json:"sender_id,omitempty"`
	Prefix          string `json:"prefix,omitempty"`
	// CallbackKey authenticates this provider's delivery report URL,
	// /v1/notification-callbacks/sms/{name}/{key}. The console generates it.
	CallbackKey string `json:"callback_key,omitempty"`
}

type smsConfig struct {
	Providers   map[string]smsProviderConfig `json:"providers"`
	Routes      map[string]string            `json:"routes"`
	CallbackKey string                       `json:"callback_key,omitempty"` // shared key of the v2.1.0 report URLs
}

type emailConfig struct {
	URL             string `json:"url"`
	Token           string `json:"token"`
	From            string `json:"from"`
	MessageIDDomain string `json:"message_id_domain"`
	PublicURL       string `json:"public_url"`
	CallbackKey     string `json:"callback_key"`
}

type whatsAppConfig struct {
	PhoneNumberID string `json:"phone_number_id"`
	AccessToken   string `json:"access_token"`
	AppSecret     string `json:"app_secret"`
	VerifyToken   string `json:"verify_token"`
	APIVersion    string `json:"api_version,omitempty"`
	Endpoint      string `json:"endpoint,omitempty"`
}

var (
	prefixPattern  = regexp.MustCompile(`^(\*|[1-9][0-9]{0,7})$`)
	numericPattern = regexp.MustCompile(`^[0-9]{1,32}$`)
	versionPattern = regexp.MustCompile(`^v[0-9]{1,3}\.[0-9]$`)
)

// secureURL accepts https, or http to a loopback host for tests and local relays.
func secureURL(raw string) bool {
	endpoint, err := url.Parse(raw)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" {
		return false
	}
	host := endpoint.Hostname()
	local := host == "127.0.0.1" || host == "::1" || host == "localhost"
	return endpoint.Scheme == "https" || (local && endpoint.Scheme == "http")
}

func goodSecret(value string) bool {
	return len(value) >= 32 && len(value) <= 256 && !strings.ContainsFunc(value, func(r rune) bool { return r < 33 || r > 126 })
}

func loadSMS(config *smsConfig, client *http.Client) (map[string]smsProvider, map[string]string, error) {
	if len(config.Providers) == 0 || len(config.Providers) > 16 || len(config.Routes) == 0 || len(config.Routes) > 256 {
		return nil, nil, errors.New("sms needs 1 to 16 providers and 1 to 256 routes")
	}
	if config.CallbackKey != "" && !goodSecret(config.CallbackKey) {
		return nil, nil, errors.New("sms callback_key must be 32 to 256 printable characters")
	}
	providers := map[string]smsProvider{}
	for name, p := range config.Providers {
		provider, err := loadSMSProvider(name, p, client)
		if err != nil {
			return nil, nil, err
		}
		if provider.key == "" && config.CallbackKey == "" {
			return nil, nil, fmt.Errorf("sms provider %s needs a callback_key for its delivery reports", name)
		}
		providers[name] = provider
	}
	for prefix, name := range config.Routes {
		if !prefixPattern.MatchString(prefix) {
			return nil, nil, fmt.Errorf("invalid sms route prefix %q", prefix)
		}
		if _, ok := providers[name]; !ok {
			return nil, nil, fmt.Errorf("sms route %s names unknown provider %q", prefix, name)
		}
	}
	return providers, config.Routes, nil
}

// loadSMSProvider checks and builds one SMS provider.
func loadSMSProvider(name string, p smsProviderConfig, client *http.Client) (smsProvider, error) {
	if !appPattern.MatchString(name) {
		return smsProvider{}, fmt.Errorf("invalid sms provider name %q", name)
	}
	if p.CallbackKey != "" && !goodSecret(p.CallbackKey) {
		return smsProvider{}, fmt.Errorf("sms provider %s: callback_key must be 32 to 256 printable characters", name)
	}
	switch p.Type {
	case "aliyun":
		if p.Endpoint == "" {
			p.Endpoint = "https://dysmsapi.aliyuncs.com"
		}
		if !secureURL(p.Endpoint) || p.AccessKeyID == "" || p.AccessKeySecret == "" || p.SignName == "" {
			return smsProvider{}, fmt.Errorf("sms provider %s: aliyun needs access_key_id, access_key_secret and sign_name", name)
		}
		return smsProvider{kind: p.Type, key: p.CallbackKey, sender: &aliyunSMS{client: client, endpoint: p.Endpoint,
			keyID: p.AccessKeyID, keySecret: p.AccessKeySecret, signName: p.SignName, now: time.Now}}, nil
	case "onewaysms":
		if p.Endpoint == "" {
			p.Endpoint = "https://gateway.onewaysms.com.my/api.aspx"
		}
		if !secureURL(p.Endpoint) || p.Username == "" || p.Password == "" || p.SenderID == "" || len(p.Prefix) > 40 {
			return smsProvider{}, fmt.Errorf("sms provider %s: onewaysms needs username, password and sender_id", name)
		}
		return smsProvider{kind: p.Type, key: p.CallbackKey, sender: &onewaySMS{client: client, endpoint: p.Endpoint,
			username: p.Username, password: p.Password, senderID: p.SenderID, prefix: p.Prefix}}, nil
	}
	return smsProvider{}, fmt.Errorf("sms provider %s: unknown type %q", name, p.Type)
}

func loadEmail(config *emailConfig, client *http.Client) (*emailGateway, error) {
	domain := strings.Split(config.MessageIDDomain, ".")
	if !secureURL(config.URL) || !goodSecret(config.Token) || !secureURL(config.PublicURL) || len(domain) < 2 ||
		len(config.MessageIDDomain) > 200 || config.From == "" || len(config.From) > 200 || !goodSecret(config.CallbackKey) {
		return nil, errors.New("email needs url, token (32+), from, message_id_domain, public_url and callback_key (32+)")
	}
	return &emailGateway{client: client, url: config.URL, token: config.Token, from: config.From, messageID: config.MessageIDDomain}, nil
}

func loadWhatsApp(config *whatsAppConfig, client *http.Client) (*whatsApp, error) {
	if config.APIVersion == "" {
		config.APIVersion = "v21.0"
	}
	if config.Endpoint == "" {
		config.Endpoint = "https://graph.facebook.com"
	}
	if !numericPattern.MatchString(config.PhoneNumberID) || config.AccessToken == "" || !goodSecret(config.AppSecret) ||
		len(config.VerifyToken) < 16 || !versionPattern.MatchString(config.APIVersion) || !secureURL(config.Endpoint) {
		return nil, errors.New("whatsapp needs phone_number_id, access_token, app_secret and verify_token (16+)")
	}
	return &whatsApp{client: client, token: config.AccessToken,
		endpoint: strings.TrimSuffix(config.Endpoint, "/") + "/" + config.APIVersion + "/" + config.PhoneNumberID + "/messages"}, nil
}

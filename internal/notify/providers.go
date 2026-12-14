package notify

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type apnsPush struct {
	client                       *http.Client
	key                          *ecdsa.PrivateKey
	keyID, team, topic, endpoint string
	mu                           sync.Mutex
	signed                       string
	expires                      time.Time
}

func (p *apnsPush) authorization() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if now.Before(p.expires) {
		return p.signed, nil
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": p.keyID})
	claims, _ := json.Marshal(map[string]any{"iss": p.team, "iat": now.Unix()})
	encode := base64.RawURLEncoding.EncodeToString
	input := encode(header) + "." + encode(claims)
	hash := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, hash[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	p.signed = "bearer " + input + "." + encode(signature)
	p.expires = now.Add(40 * time.Minute)
	return p.signed, nil
}

func (p *apnsPush) Send(ctx context.Context, token string, message Message) Result {
	auth, err := p.authorization()
	if err != nil {
		return Result{Outcome: Retry, Reason: "signing_failed"}
	}
	topic, pushType, priority, collapse := p.topic, "alert", "", ""
	var payload map[string]any
	switch {
	case !message.CallID.Zero():
		topic, pushType, priority = p.topic+".voip", "voip", "10"
		payload = map[string]any{
			"aps": map[string]any{}, "conversation_id": message.ConversationID.String(),
			"call_id": message.CallID.String(), "event": "incoming_call", "expires_at": message.ExpiresAt.Format(time.RFC3339Nano),
		}
	case !message.NotificationID.Zero():
		alert := map[string]any{}
		if message.LocKey != "" {
			alert["loc-key"], alert["loc-args"] = message.LocKey, nonNil(message.LocArgs)
		} else {
			alert["title"], alert["body"] = message.Title, message.Body
		}
		aps := map[string]any{"alert": alert}
		if message.Badge != nil {
			aps["badge"] = *message.Badge
		}
		if message.Sound != "" {
			aps["sound"] = message.Sound
		}
		if message.Image != "" {
			aps["mutable-content"] = 1
		}
		payload = map[string]any{"aps": aps, "notification_id": message.NotificationID.String(), "category": message.Category}
		for key, value := range map[string]string{"link": message.Link, "image": message.Image} {
			if value != "" {
				payload[key] = value
			}
		}
		if len(message.Data) > 0 {
			payload["data"] = message.Data
		}
		priority, collapse = "5", message.CollapseKey
		if message.High {
			priority = "10"
		}
	default:
		payload = map[string]any{
			"aps":             map[string]any{"alert": map[string]string{"loc-key": "IM_NEW_MESSAGE"}},
			"conversation_id": message.ConversationID.String(), "sequence": strconv.FormatInt(message.Sequence, 10),
		}
		collapse = message.ConversationID.String()
	}
	request, err := pushRequest(ctx, p.endpoint+"/3/device/"+url.PathEscape(token), auth, payload)
	if err != nil {
		return Result{Outcome: Rejected, Reason: "invalid_request"}
	}
	request.Header.Set("apns-topic", topic)
	request.Header.Set("apns-push-type", pushType)
	if priority != "" {
		request.Header.Set("apns-priority", priority)
	}
	request.Header.Set("apns-expiration", strconv.FormatInt(message.ExpiresAt.Unix(), 10))
	if collapse != "" {
		request.Header.Set("apns-collapse-id", collapse)
	}
	status, response, err := executePush(p.client, request)
	var reply struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(response, &reply)
	result := classifyPush(status, err, reply.Reason)
	if status == 410 || (status == 400 && reply.Reason == "BadDeviceToken") {
		result.Outcome = InvalidToken
	}
	return result
}

type fcmPush struct {
	client   *http.Client
	tokens   oauth2.TokenSource
	endpoint string
}

func (p *fcmPush) Send(ctx context.Context, token string, message Message) Result {
	credential, err := p.tokens.Token()
	if err != nil {
		return Result{Outcome: Retry, Reason: "credentials_failed"}
	}
	ttl := strconv.FormatInt(max(0, int64(time.Until(message.ExpiresAt).Seconds())), 10) + "s"
	var body map[string]any
	switch {
	case !message.CallID.Zero():
		body = map[string]any{
			"token": token,
			"data": map[string]string{
				"event": "incoming_call", "conversation_id": message.ConversationID.String(),
				"call_id": message.CallID.String(), "expires_at": message.ExpiresAt.Format(time.RFC3339Nano),
			},
			"android": map[string]string{"priority": "HIGH", "ttl": ttl},
		}
	case !message.NotificationID.Zero():
		data := map[string]string{"notification_id": message.NotificationID.String(), "category": message.Category}
		for key, value := range message.Data {
			if _, reserved := data[key]; !reserved {
				data[key] = value
			}
		}
		if message.Link != "" {
			data["link"] = message.Link
		}
		shown := map[string]any{}
		if message.LocKey != "" {
			shown["body_loc_key"], shown["body_loc_args"] = message.LocKey, nonNil(message.LocArgs)
		} else {
			shown["title"], shown["body"] = message.Title, message.Body
		}
		for key, value := range map[string]string{"image": message.Image, "sound": message.Sound, "tag": message.CollapseKey} {
			if value != "" {
				shown[key] = value
			}
		}
		android := map[string]any{"ttl": ttl, "priority": "NORMAL", "notification": shown}
		if message.High {
			android["priority"] = "HIGH"
		}
		if message.CollapseKey != "" {
			android["collapse_key"] = message.CollapseKey
		}
		if message.Badge != nil {
			shown["notification_count"] = *message.Badge
		}
		body = map[string]any{"token": token, "data": data, "android": android}
	default:
		body = map[string]any{
			"token": token,
			"data":  map[string]string{"conversation_id": message.ConversationID.String(), "sequence": strconv.FormatInt(message.Sequence, 10)},
			"android": map[string]any{"ttl": ttl, "notification": map[string]string{
				"body_loc_key": "im_new_message", "tag": message.ConversationID.String()}},
		}
	}
	request, err := pushRequest(ctx, p.endpoint, "Bearer "+credential.AccessToken, map[string]any{"message": body})
	if err != nil {
		return Result{Outcome: Rejected, Reason: "invalid_request"}
	}
	status, response, err := executePush(p.client, request)
	var reply struct {
		Error struct {
			Status string `json:"status"`
		} `json:"error"`
	}
	_ = json.Unmarshal(response, &reply)
	result := classifyPush(status, err, reply.Error.Status)
	if status == 404 && bytes.Contains(response, []byte(`"UNREGISTERED"`)) {
		result.Outcome, result.Reason = InvalidToken, "UNREGISTERED"
	}
	return result
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func pushRequest(ctx context.Context, endpoint, auth string, payload any) (*http.Request, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", auth)
	request.Header.Set("Content-Type", "application/json")
	return request, nil
}

func executePush(client *http.Client, request *http.Request) (int, []byte, error) {
	reply, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer reply.Body.Close()
	data, err := io.ReadAll(io.LimitReader(reply.Body, 8192))
	return reply.StatusCode, data, err
}

var reasonPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func classifyPush(status int, err error, reason string) Result {
	if !reasonPattern.MatchString(reason) {
		reason = ""
	}
	result := Result{Status: status, Reason: reason}
	switch {
	case err != nil:
		result.Outcome, result.Reason = Retry, "network_error"
	case status == 408 || status == 429 || status >= 500:
		result.Outcome = Retry
	case status >= 200 && status < 300:
		result.Outcome = Accepted
	default:
		result.Outcome = Rejected
	}
	return result
}

type apnsConfig struct {
	KeyFile string `json:"key_file"`
	KeyID   string `json:"key_id"`
	TeamID  string `json:"team_id"`
	Topic   string `json:"topic"`
	Sandbox bool   `json:"sandbox"`
	PushKit bool   `json:"pushkit"`
}

type fcmConfig struct {
	CredentialsFile string `json:"credentials_file"`
	ProjectID       string `json:"project_id"`
}

type appConfig struct {
	APNS *apnsConfig `json:"apns"`
	FCM  *fcmConfig  `json:"fcm"`
}

var projectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// LoadConfig reads IM_PUSH_CONFIG: {"apps": {"<id>": {"apns": …, "fcm": …}}},
// or the earlier single-app document {"apns": …, "fcm": …}, which becomes the
// app "default".
func (s *Service) LoadConfig(ctx context.Context, source io.Reader) error {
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
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errors.New("expected one push configuration document")
	}
	configs := document.Apps
	switch {
	case configs != nil && (document.APNS != nil || document.FCM != nil):
		return errors.New("push configuration mixes apps with a top-level apns or fcm")
	case configs == nil:
		configs = map[string]appConfig{"default": document.appConfig}
	case len(configs) == 0 || len(configs) > 32:
		return errors.New("push configuration needs 1 to 32 apps")
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	apps := make(map[string]App, len(configs))
	for id, config := range configs {
		if !appPattern.MatchString(id) {
			return fmt.Errorf("invalid push app id %q", id)
		}
		app, err := loadApp(ctx, client, config)
		if err != nil {
			return fmt.Errorf("push app %s: %w", id, err)
		}
		apps[id] = app
	}
	messaging := httpClient()
	if document.SMS != nil {
		providers, routes, err := loadSMS(document.SMS, messaging)
		if err != nil {
			return err
		}
		s.sms, s.smsRoutes, s.keys.sms = providers, routes, document.SMS.CallbackKey
	}
	if document.Email != nil {
		gateway, err := loadEmail(document.Email, messaging)
		if err != nil {
			return err
		}
		s.email, s.keys.email, s.keys.publicURL = gateway, document.Email.CallbackKey, strings.TrimSuffix(document.Email.PublicURL, "/")
		mac := hmac.New(sha256.New, []byte(document.Email.Token))
		mac.Write([]byte("notify unsubscribe"))
		s.keys.unsubscribe = mac.Sum(nil)
	}
	if document.WhatsApp != nil {
		sender, err := loadWhatsApp(document.WhatsApp, messaging)
		if err != nil {
			return err
		}
		s.whatsapp, s.keys.whatsAppSecret, s.keys.whatsAppVerify = sender, document.WhatsApp.AppSecret, document.WhatsApp.VerifyToken
	}
	s.Configure(apps)
	return nil
}

func loadApp(ctx context.Context, client *http.Client, config appConfig) (App, error) {
	var app App
	if options := config.APNS; options != nil {
		raw, err := os.ReadFile(options.KeyFile)
		if err != nil {
			return App{}, err
		}
		block, _ := pem.Decode(raw)
		if block == nil {
			return App{}, errors.New("invalid APNs private key")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		key, ok := parsed.(*ecdsa.PrivateKey)
		if err != nil || !ok || key.Curve != elliptic.P256() || options.KeyID == "" || options.TeamID == "" || options.Topic == "" {
			return App{}, errors.New("invalid APNs configuration")
		}
		endpoint := "https://api.push.apple.com"
		if options.Sandbox {
			endpoint = "https://api.sandbox.push.apple.com"
		}
		apns := &apnsPush{client: client, key: key, keyID: options.KeyID, team: options.TeamID, topic: options.Topic, endpoint: endpoint}
		app.APNs = apns
		if options.PushKit {
			app.PushKit = apns
		}
	}
	if options := config.FCM; options != nil {
		if !projectPattern.MatchString(options.ProjectID) {
			return App{}, errors.New("invalid FCM project id")
		}
		raw, err := os.ReadFile(options.CredentialsFile)
		if err != nil {
			return App{}, err
		}
		credentials, err := google.JWTConfigFromJSON(raw, "https://www.googleapis.com/auth/firebase.messaging")
		if err != nil {
			return App{}, errors.New("invalid FCM service account credentials")
		}
		credentials.TokenURL = "https://oauth2.googleapis.com/token"
		app.FCM = &fcmPush{client: client, tokens: credentials.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, client)),
			endpoint: "https://fcm.googleapis.com/v1/projects/" + options.ProjectID + "/messages:send"}
	}
	return app, nil
}

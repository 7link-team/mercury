package support

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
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

func (p *apnsPush) Send(ctx context.Context, token string, notice PushNotification) PushResult {
	auth, err := p.authorization()
	if err != nil {
		return PushRetry
	}
	payload := map[string]any{
		"aps":             map[string]any{"alert": map[string]string{"loc-key": "IM_NEW_MESSAGE"}},
		"conversation_id": notice.ConversationID.String(), "sequence": strconv.FormatInt(notice.Sequence, 10),
	}
	topic, pushType := p.topic, "alert"
	if !notice.CallID.Zero() {
		topic, pushType = p.topic+".voip", "voip"
		payload = map[string]any{
			"aps": map[string]any{}, "conversation_id": notice.ConversationID.String(),
			"call_id": notice.CallID.String(), "event": "incoming_call", "expires_at": notice.ExpiresAt.Format(time.RFC3339Nano),
		}
	}
	request, err := pushRequest(ctx, p.endpoint+"/3/device/"+url.PathEscape(token), auth, payload)
	if err != nil {
		return PushRejected
	}
	request.Header.Set("apns-topic", topic)
	request.Header.Set("apns-push-type", pushType)
	if !notice.CallID.Zero() {
		request.Header.Set("apns-priority", "10")
	}
	request.Header.Set("apns-expiration", strconv.FormatInt(notice.ExpiresAt.Unix(), 10))
	if notice.CallID.Zero() {
		request.Header.Set("apns-collapse-id", notice.ConversationID.String())
	}
	status, response, err := executePush(p.client, request)
	if status == 410 || (status == 400 && bytes.Contains(response, []byte("BadDeviceToken"))) {
		return PushInvalidToken
	}
	return classifyPush(status, err)
}

type fcmPush struct {
	client   *http.Client
	tokens   oauth2.TokenSource
	endpoint string
}

func (p *fcmPush) Send(ctx context.Context, token string, notice PushNotification) PushResult {
	credential, err := p.tokens.Token()
	if err != nil {
		return PushRetry
	}
	payload := map[string]any{"message": map[string]any{
		"token":   token,
		"data":    map[string]string{"conversation_id": notice.ConversationID.String(), "sequence": strconv.FormatInt(notice.Sequence, 10)},
		"android": map[string]any{"ttl": strconv.FormatInt(max(0, int64(time.Until(notice.ExpiresAt).Seconds())), 10) + "s", "notification": map[string]string{"body_loc_key": "im_new_message", "tag": notice.ConversationID.String()}},
	}}
	if !notice.CallID.Zero() {
		payload = map[string]any{"message": map[string]any{
			"token": token,
			"data": map[string]string{
				"event": "incoming_call", "conversation_id": notice.ConversationID.String(),
				"call_id": notice.CallID.String(), "expires_at": notice.ExpiresAt.Format(time.RFC3339Nano),
			},
			"android": map[string]string{
				"priority": "HIGH",
				"ttl":      strconv.FormatInt(max(0, int64(time.Until(notice.ExpiresAt).Seconds())), 10) + "s",
			},
		}}
	}
	request, err := pushRequest(ctx, p.endpoint, "Bearer "+credential.AccessToken, payload)
	if err != nil {
		return PushRejected
	}
	status, response, err := executePush(p.client, request)
	if status == 404 && bytes.Contains(response, []byte(`"UNREGISTERED"`)) {
		return PushInvalidToken
	}
	return classifyPush(status, err)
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

func classifyPush(status int, err error) PushResult {
	switch {
	case err != nil || status == 408 || status == 429 || status >= 500:
		return PushRetry
	case status >= 200 && status < 300:
		return PushAccepted
	default:
		return PushRejected
	}
}

func (s *Service) LoadPushConfig(ctx context.Context, source io.Reader) error {
	var config struct {
		APNS *struct {
			KeyFile string `json:"key_file"`
			KeyID   string `json:"key_id"`
			TeamID  string `json:"team_id"`
			Topic   string `json:"topic"`
			Sandbox bool   `json:"sandbox"`
			PushKit bool   `json:"pushkit"`
		} `json:"apns"`
		FCM *struct {
			CredentialsFile string `json:"credentials_file"`
			ProjectID       string `json:"project_id"`
		} `json:"fcm"`
	}
	decoder := json.NewDecoder(io.LimitReader(source, 65536))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return errors.New("expected one push configuration document")
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var apns, fcm PushProvider
	if options := config.APNS; options != nil {
		raw, err := os.ReadFile(options.KeyFile)
		if err != nil {
			return err
		}
		block, _ := pem.Decode(raw)
		if block == nil {
			return errors.New("invalid APNs private key")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		key, ok := parsed.(*ecdsa.PrivateKey)
		if err != nil || !ok || key.Curve != elliptic.P256() || options.KeyID == "" || options.TeamID == "" || options.Topic == "" {
			return errors.New("invalid APNs configuration")
		}
		endpoint := "https://api.push.apple.com"
		if options.Sandbox {
			endpoint = "https://api.sandbox.push.apple.com"
		}
		apns = &apnsPush{client: client, key: key, keyID: options.KeyID, team: options.TeamID, topic: options.Topic, endpoint: endpoint}
	}
	if options := config.FCM; options != nil {
		if !slugPattern.MatchString(options.ProjectID) {
			return errors.New("invalid FCM project id")
		}
		raw, err := os.ReadFile(options.CredentialsFile)
		if err != nil {
			return err
		}
		credentials, err := google.JWTConfigFromJSON(raw, "https://www.googleapis.com/auth/firebase.messaging")
		if err != nil {
			return errors.New("invalid FCM service account credentials")
		}
		credentials.TokenURL = "https://oauth2.googleapis.com/token"
		fcm = &fcmPush{client: client, tokens: credentials.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, client)),
			endpoint: "https://fcm.googleapis.com/v1/projects/" + options.ProjectID + "/messages:send"}
	}
	s.ConfigurePush(apns, fcm)
	if config.APNS != nil && config.APNS.PushKit {
		s.push["pushkit"] = apns
	}
	return nil
}

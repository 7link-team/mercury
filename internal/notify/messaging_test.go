package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNormalizeAddresses(t *testing.T) {
	for in, want := range map[string]string{"+60 12-345 6789": "+60123456789", "+86 (138) 0013 8000": "+8613800138000"} {
		if got, ok := NormalizePhone(in); !ok || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"0123456789", "+0123456789", "+60", "+601234567890123456", "60123456789"} {
		if _, ok := NormalizePhone(bad); ok {
			t.Errorf("NormalizePhone(%q) accepted", bad)
		}
	}
	if got, ok := NormalizeEmail("Ana.Lee@Example.COM"); !ok || got != "Ana.Lee@example.com" {
		t.Errorf("NormalizeEmail = %q, %v", got, ok)
	}
	for _, bad := range []string{"Ana <ana@example.com>", "ana@localhost", "ana", "a@b.c\r\nBcc: x@y.z"} {
		if _, ok := NormalizeEmail(bad); ok {
			t.Errorf("NormalizeEmail(%q) accepted", bad)
		}
	}
	if addressHint("+60123456789") != "6789" || addressHint("ana@example.com") != "@example.com" || addressHint("+6012") != "" {
		t.Error("addressHint")
	}
}

func TestRouteLongestPrefix(t *testing.T) {
	s := New(nil)
	s.active.Store(&providers{smsRoutes: map[string]string{"6": "asia", "60": "oneway", "86": "aliyun", "*": "global"}})
	for phone, want := range map[string][2]string{"+60123456789": {"oneway", "60"}, "+65812345678": {"asia", "6"},
		"+8613800138000": {"aliyun", "86"}, "+14155550100": {"global", ""}} {
		if provider, region := s.route(phone); provider != want[0] || region != want[1] {
			t.Errorf("route(%s) = %s %s, want %v", phone, provider, region, want)
		}
	}
	s.active.Store(&providers{smsRoutes: map[string]string{"60": "oneway"}})
	if provider, _ := s.route("+14155550100"); provider != "" {
		t.Errorf("unrouted number got %q", provider)
	}
}

func TestTemplateValidation(t *testing.T) {
	good := Template{Key: "login_code", Channel: "sms", Body: "Code {{code}}", Variables: []string{"code"},
		ProviderRefs: map[string]string{"aliyun-cn": "SMS_123"}}
	if !good.validate() || good.Locale != "*" {
		t.Fatalf("valid template refused: %+v", good)
	}
	for name, change := range map[string]func(*Template){
		"undeclared variable": func(t *Template) { t.Body = "Code {{pin}}" },
		"duplicate variable":  func(t *Template) { t.Variables = []string{"code", "code"} },
		"sms subject":         func(t *Template) { t.Subject = "Hi" },
		"email no subject":    func(t *Template) { t.Channel = "email" },
		"bad channel":         func(t *Template) { t.Channel = "fax" },
		"empty body":          func(t *Template) { t.Body = "  " },
		"bad ref":             func(t *Template) { t.ProviderRefs = map[string]string{"aliyun": "has space"} },
		"bad locale":          func(t *Template) { t.Locale = "english!" },
		"html on push":        func(t *Template) { t.Channel = "push"; t.HTML = "<b>x</b>" },
	} {
		c := good
		c.Locale = ""
		change(&c)
		if c.validate() {
			t.Errorf("%s: accepted", name)
		}
	}
	email := Template{Key: "welcome", Channel: "email", Subject: "Hi {{name}}", Body: "Welcome", HTML: "<p>{{name}}</p>", Variables: []string{"name"}}
	if !email.validate() {
		t.Error("email template refused")
	}
}

func TestFillAndEscape(t *testing.T) {
	if got := fill("Hi {{ name }}, {{code}}{{missing}}", map[string]string{"name": "Ana", "code": "1"}); got != "Hi Ana, 1" {
		t.Errorf("fill = %q", got)
	}
	if got := fill("<p>{{name}}</p>", htmlEscaped(map[string]string{"name": `<script>"x"</script>`})); strings.Contains(got, "<script>") {
		t.Errorf("html not escaped: %q", got)
	}
}

func TestSegments(t *testing.T) {
	for text, want := range map[string]int{strings.Repeat("a", 160): 1, strings.Repeat("a", 161): 2, strings.Repeat("a", 306): 2,
		strings.Repeat("你", 70): 1, strings.Repeat("你", 71): 2, "😀": 1} {
		if got := segments(text); got != want {
			t.Errorf("segments(%d runes) = %d, want %d", len([]rune(text)), got, want)
		}
	}
}

func TestOneWaySMS(t *testing.T) {
	var query map[string][]string
	reply := "123456"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		io.WriteString(w, reply)
	}))
	defer server.Close()
	p := &onewaySMS{client: server.Client(), endpoint: server.URL, username: "u", password: "p", senderID: "INFO", prefix: "RM0.00 "}
	result := p.Send(context.Background(), Envelope{To: "+60123456789", Text: "Code 1"})
	if result.Outcome != Accepted || result.MessageID != "123456" || result.Segments != 1 {
		t.Fatalf("result %+v", result)
	}
	if query["mobileno"][0] != "60123456789" || query["languagetype"][0] != "1" || query["message"][0] != "RM0.00 Code 1" ||
		query["senderid"][0] != "INFO" {
		t.Errorf("query %v", query)
	}
	p.Send(context.Background(), Envelope{To: "+60123456789", Text: "验证码"})
	if query["languagetype"][0] != "2" || query["message"][0] != "0052004D0030002E0030003000209A8C8BC17801" {
		t.Errorf("unicode query %v", query)
	}
	for body, want := range map[string]Outcome{"-300": InvalidToken, "-600": Rejected, "-100": Rejected, "oops": Retry} {
		reply = body
		if got := p.Send(context.Background(), Envelope{To: "+60123456789", Text: "x"}); got.Outcome != want {
			t.Errorf("reply %s: outcome %v, want %v", body, got.Outcome, want)
		}
	}
}

func TestAliyunSMS(t *testing.T) {
	var request *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = r
		io.WriteString(w, `{"Code":"OK","BizId":"900^1","RequestId":"r"}`)
	}))
	defer server.Close()
	p := &aliyunSMS{client: server.Client(), endpoint: server.URL, keyID: "id", keySecret: "secret", signName: "七联",
		now: func() time.Time { return time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC) }}
	if got := p.Send(context.Background(), Envelope{To: "+8613800138000"}); got.Outcome != Rejected || got.Reason != "template_unmapped" {
		t.Errorf("no template: %+v", got)
	}
	result := p.Send(context.Background(), Envelope{Delivery: 42, To: "+8613800138000", Template: "SMS_1", Params: map[string]string{"code": "12"}})
	if result.Outcome != Accepted || result.MessageID != "900^1" {
		t.Fatalf("result %+v", result)
	}
	q := request.URL.Query()
	if q.Get("PhoneNumbers") != "13800138000" || q.Get("OutId") != "42" || q.Get("TemplateParam") != `{"code":"12"}` || q.Get("SignName") != "七联" {
		t.Errorf("query %v", q)
	}
	if request.Header.Get("x-acs-action") != "SendSms" || !strings.HasPrefix(request.Header.Get("Authorization"),
		"ACS3-HMAC-SHA256 Credential=id,SignedHeaders=host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version,Signature=") {
		t.Errorf("headers %v", request.Header)
	}
	if !strings.Contains(request.URL.RawQuery, "SignName=%E4%B8%83%E8%81%94") || strings.Contains(request.URL.RawQuery, "+") {
		t.Errorf("raw query %s", request.URL.RawQuery)
	}
	for code, want := range map[string]Outcome{"isv.MOBILE_NUMBER_ILLEGAL": InvalidToken, "Throttling.User": Retry, "isv.AMOUNT_NOT_ENOUGH": Rejected} {
		if got := aliyunResult(200, code, ""); got.Outcome != want || !strings.HasPrefix(got.Reason, "aliyun:") {
			t.Errorf("%s: %+v", code, got)
		}
	}
	p.Send(context.Background(), Envelope{To: "+60123456789", Template: "SMS_1"})
	if request.URL.Query().Get("PhoneNumbers") != "60123456789" {
		t.Errorf("international number %s", request.URL.Query().Get("PhoneNumbers"))
	}
}

func TestWhatsApp(t *testing.T) {
	var body map[string]any
	status, reply := 200, `{"messages":[{"id":"wamid.X"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing token")
		}
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(status)
		io.WriteString(w, reply)
	}))
	defer server.Close()
	p := &whatsApp{client: server.Client(), endpoint: server.URL, token: "token"}
	result := p.Send(context.Background(), Envelope{To: "+60123456789", Locale: "ms-MY", Template: "order_update",
		Params: map[string]string{"order": "1029", "eta": "Friday"}, Order: []string{"order", "eta"}})
	if result.Outcome != Accepted || result.MessageID != "wamid.X" {
		t.Fatalf("result %+v", result)
	}
	template := body["template"].(map[string]any)
	if body["to"] != "60123456789" || template["name"] != "order_update" || template["language"].(map[string]any)["code"] != "ms_MY" {
		t.Errorf("body %v", body)
	}
	parameters := template["components"].([]any)[0].(map[string]any)["parameters"].([]any)
	if len(parameters) != 2 || parameters[0].(map[string]any)["text"] != "1029" {
		t.Errorf("parameters %v", parameters)
	}
	for code, want := range map[string]Outcome{"131026": InvalidToken, "130429": Retry, "132001": Rejected} {
		status, reply = 400, `{"error":{"code":`+code+`}}`
		if got := p.Send(context.Background(), Envelope{To: "+60123456789", Template: "t"}); got.Outcome != want {
			t.Errorf("code %s: %+v", code, got)
		}
	}
}

func TestEmailGateway(t *testing.T) {
	var mail map[string]string
	var auth, key string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, key = r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")
		json.NewDecoder(r.Body).Decode(&mail)
		w.WriteHeader(202)
	}))
	defer server.Close()
	p := &emailGateway{client: server.Client(), url: server.URL, token: "t", from: "notify@example.com", messageID: "example.com"}
	result := p.Send(context.Background(), Envelope{Delivery: 7, To: "ana@example.com", Subject: "Hi", Text: "Body",
		HTML: "<p>Body</p>", Unsubscribe: "https://im.example.com/u"})
	if result.Outcome != Accepted || result.MessageID != key || !strings.HasPrefix(key, "<n7.") || auth != "Bearer t" {
		t.Fatalf("result %+v key %s auth %s", result, key, auth)
	}
	if mail["mailbox"] != "notify@example.com" || mail["html"] != "<p>Body</p>" || mail["list_unsubscribe"] != "https://im.example.com/u" {
		t.Errorf("mail %v", mail)
	}
}

func TestReports(t *testing.T) {
	if r, ok := OneWayReport("88", "1"); !ok || !r.Delivered || r.MessageID != "88" {
		t.Errorf("oneway 1: %+v", r)
	}
	if r, ok := OneWayReport("88", "-1"); !ok || r.Delivered {
		t.Errorf("oneway -1: %+v", r)
	}
	if _, ok := OneWayReport("88", "100"); ok {
		t.Error("interim status 100 applied")
	}
	reports, err := AliyunReports([]byte(`[{"success":true,"biz_id":"900^1","out_id":"42"},{"success":false,"err_code":"MK:0001","biz_id":"900^2"}]`))
	if err != nil || len(reports) != 2 || reports[0].Delivery != 42 || reports[1].Delivered || reports[1].Reason != "aliyun:MK:0001" {
		t.Errorf("aliyun %+v %v", reports, err)
	}
	reports, err = WhatsAppReports([]byte(`{"entry":[{"changes":[{"value":{"statuses":[{"id":"wamid.A","status":"delivered"},
		{"id":"wamid.B","status":"sent"},{"id":"wamid.C","status":"failed","errors":[{"code":131026}]}]}}]}]}`))
	if err != nil || len(reports) != 2 || !reports[0].Delivered || reports[1].Reason != "whatsapp:131026" {
		t.Errorf("whatsapp %+v %v", reports, err)
	}
	s := New(nil)
	s.active.Store(&providers{keys: callbackKeys{sms: "k", whatsAppSecret: "secret", whatsAppVerify: "verify-token-123"}})
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write([]byte("{}"))
	if !s.WhatsAppSigned([]byte("{}"), "sha256="+hex.EncodeToString(mac.Sum(nil))) || s.WhatsAppSigned([]byte("{ }"), "sha256="+hex.EncodeToString(mac.Sum(nil))) {
		t.Error("whatsapp signature")
	}
	if !s.CallbackKey("sms", "k") || s.CallbackKey("sms", "x") || s.CallbackKey("email", "") || !s.WhatsAppVerify("subscribe", "verify-token-123") {
		t.Error("callback keys")
	}
	s.active.Store(&providers{sms: map[string]smsProvider{"oneway-a": {kind: "onewaysms", key: "key-a"}, "legacy": {kind: "aliyun"}}})
	if kind, ok := s.SMSCallback("oneway-a", "key-a"); !ok || kind != "onewaysms" {
		t.Error("provider key refused")
	}
	for _, c := range [][2]string{{"oneway-a", "key-b"}, {"oneway-b", "key-a"}, {"legacy", ""}, {"", ""}} {
		if _, ok := s.SMSCallback(c[0], c[1]); ok {
			t.Errorf("accepted %v", c)
		}
	}
}

func TestSMSCallbackKeys(t *testing.T) {
	provider := func(key string) string {
		document := `{"type":"onewaysms","endpoint":"https://sms.example.com","username":"u","password":"p","sender_id":"S"`
		if key != "" {
			document += `,"callback_key":"` + key + `"`
		}
		return document + "}"
	}
	routes := func(key string) json.RawMessage {
		if key == "" {
			return json.RawMessage(`{"routes":{"*":"a"}}`)
		}
		return json.RawMessage(`{"routes":{"*":"a"},"callback_key":"` + key + `"}`)
	}
	good, shared := strings.Repeat("p", 32), strings.Repeat("s", 32)
	for _, c := range []struct {
		own, shared string
		ok          bool
	}{{good, "", true}, {"", shared, true}, {good, shared, true}, {"", "", false}, {"short", "", false}, {good, "short", false}} {
		err := CheckItems(Items{{KindSMS, "a"}: json.RawMessage(provider(c.own)), {KindSMSRoutes, "default"}: routes(c.shared)})
		if (err == nil) != c.ok {
			t.Errorf("own %q shared %q: %v", c.own, c.shared, err)
		}
	}
	// A provider's key reaches its report URL check.
	s := New(nil)
	if err := s.ApplyConfig(Items{{KindSMS, "a"}: json.RawMessage(provider(good)), {KindSMSRoutes, "default"}: routes(shared)}); err != nil {
		t.Fatal(err)
	}
	if kind, ok := s.SMSCallback("a", good); !ok || kind != "onewaysms" || !s.CallbackKey("sms", shared) || s.CallbackKey("sms", good) {
		t.Error("keys in effect")
	}
}

func TestUnsubscribeToken(t *testing.T) {
	s := New(nil)
	s.active.Store(&providers{keys: callbackKeys{publicURL: "https://im.example.com", unsubscribe: []byte("key")}})
	link := s.unsubscribeURL(17, 99, "shop", "promo.flash")
	token := strings.TrimPrefix(link, "https://im.example.com/v1/notification-unsubscribe?token=")
	if token == link || s.Unsubscribe(context.Background(), token, false) != nil {
		t.Fatalf("token %s refused", link)
	}
	tampered := token[:len(token)-2] + "AA"
	if s.Unsubscribe(context.Background(), tampered, false) == nil || s.Unsubscribe(context.Background(), "x.y", false) == nil {
		t.Error("tampered token accepted")
	}
}

func TestLoadMessagingConfig(t *testing.T) {
	s := New(nil)
	config := `{"sms":{"providers":{"oneway":{"type":"onewaysms","username":"u","password":"p","sender_id":"INFO"},
		"aliyun-cn":{"type":"aliyun","access_key_id":"a","access_key_secret":"b","sign_name":"S"}},
		"routes":{"60":"oneway","*":"aliyun-cn"},"callback_key":"` + strings.Repeat("k", 32) + `"},
		"email":{"url":"https://mail.example.com/send","token":"` + strings.Repeat("t", 32) + `","from":"notify@example.com",
		"message_id_domain":"example.com","public_url":"https://im.example.com","callback_key":"` + strings.Repeat("e", 32) + `"},
		"whatsapp":{"phone_number_id":"1234","access_token":"x","app_secret":"` + strings.Repeat("s", 32) + `","verify_token":"verify-token-123"}}`
	if err := s.LoadConfig(context.Background(), strings.NewReader(config)); err != nil {
		t.Fatal(err)
	}
	if p := s.current(); len(p.sms) != 2 || p.email == nil || p.whatsapp == nil || !s.configured("sms", "default") || s.configured("push", "default") {
		t.Errorf("configured %+v", s)
	}
	for name, bad := range map[string]string{
		"unknown route":  `{"sms":{"providers":{"a":{"type":"onewaysms","username":"u","password":"p","sender_id":"I"}},"routes":{"60":"b"},"callback_key":"` + strings.Repeat("k", 32) + `"}}`,
		"short key":      `{"sms":{"providers":{"a":{"type":"onewaysms","username":"u","password":"p","sender_id":"I"}},"routes":{"60":"a"},"callback_key":"k"}}`,
		"bad prefix":     `{"sms":{"providers":{"a":{"type":"onewaysms","username":"u","password":"p","sender_id":"I"}},"routes":{"+60":"a"},"callback_key":"` + strings.Repeat("k", 32) + `"}}`,
		"unknown type":   `{"sms":{"providers":{"a":{"type":"twilio"}},"routes":{"60":"a"},"callback_key":"` + strings.Repeat("k", 32) + `"}}`,
		"http email url": `{"email":{"url":"http://mail.example.com","token":"` + strings.Repeat("t", 32) + `","from":"a","message_id_domain":"e.com","public_url":"https://x.com","callback_key":"` + strings.Repeat("e", 32) + `"}}`,
	} {
		if err := New(nil).LoadConfig(context.Background(), strings.NewReader(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

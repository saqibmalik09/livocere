package push

import (
	"errors"
	"testing"
	"time"
)

func TestValidRoute(t *testing.T) {
	cases := []struct {
		dest   string
		params map[string]string
		ok     bool
	}{
		{"conversation", map[string]string{"conv_id": "123", "peer_id": "9"}, true},
		{"post", map[string]string{"post_id": "1", "comment_id": "2"}, true},
		{"home", nil, true},
		{"conversation", map[string]string{"conv_id": "https://evil"}, false},
		{"conversation", map[string]string{"url": "1"}, false},
		{"webview", nil, false},
		{"live", map[string]string{"room_id": "123456789012345678901"}, false},
	}
	for _, c := range cases {
		if got := ValidRoute(c.dest, c.params); got != c.ok {
			t.Errorf("ValidRoute(%q,%v)=%v want %v", c.dest, c.params, got, c.ok)
		}
	}
}

func TestPrefs(t *testing.T) {
	if !Allowed(CatMessages, 0) || !Allowed(CatAccount, -1) {
		t.Fatal("defaults must be on; account notices are not mutable")
	}
	muted, ok := ApplyPrefs(0, map[string]bool{"messages": false, "live": false})
	if !ok || Allowed(CatMessages, muted) || Allowed(CatLive, muted) || !Allowed(CatMentions, muted) {
		t.Fatalf("apply off: muted=%b", muted)
	}
	muted, _ = ApplyPrefs(muted, map[string]bool{"messages": true})
	if !Allowed(CatMessages, muted) {
		t.Fatal("re-enable failed")
	}
	if _, ok := ApplyPrefs(0, map[string]bool{"account": false}); ok {
		t.Fatal("account must not be toggleable")
	}
	if _, ok := ApplyPrefs(0, map[string]bool{"nope": false}); ok {
		t.Fatal("unknown category accepted")
	}
	if Allowed("nope", 0) {
		t.Fatal("unknown category allowed")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		err  error
		want Outcome
	}{
		{&FCMError{Status: 404, Code: "UNREGISTERED"}, OutcomeDead},
		{&FCMError{Status: 400, Code: "INVALID_ARGUMENT", Message: "The registration token is not a valid FCM registration token"}, OutcomeDead},
		{&FCMError{Status: 400, Code: "INVALID_ARGUMENT", Message: "Invalid value at 'message.data'"}, OutcomeReject},
		{&FCMError{Status: 429, Code: "QUOTA_EXCEEDED"}, OutcomeRetry},
		{&FCMError{Status: 503, Code: "UNAVAILABLE"}, OutcomeRetry},
		{&FCMError{Status: 403, Code: "SENDER_ID_MISMATCH"}, OutcomeDead},
		{&FCMError{Status: 401}, OutcomeConfig},
		{errors.New("fcm not configured"), OutcomeConfig},
		{errors.New("context deadline exceeded"), OutcomeRetry},
	}
	for _, c := range cases {
		if got := Classify(c.err); got != c.want {
			t.Errorf("Classify(%v)=%v want %v", c.err, got, c.want)
		}
	}
}

func TestParseFCMError(t *testing.T) {
	body := []byte(`{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`)
	fe := parseFCMError(404, body)
	if fe.Code != "UNREGISTERED" || !IsDeadToken(fe) {
		t.Fatalf("got %+v", fe)
	}
}

func TestBackoff(t *testing.T) {
	prev := time.Duration(0)
	for a := 1; a <= 4; a++ {
		d := Backoff(a)
		if d <= prev/2 || d > 36*time.Minute {
			t.Fatalf("attempt %d backoff %v", a, d)
		}
		prev = d
	}
}

func TestPayloadShape(t *testing.T) {
	s := &Sender{BrandImageURL: func() string { return "https://cdn/x.png" }}
	spec, _ := Lookup(CatMessages)
	p := s.payload("tok", 7, spec, Note{Category: CatMessages, Title: "A", Body: "hi", Dest: "conversation",
		Params: map[string]string{"conv_id": "5"}, Tag: "c5"})
	msg := p["message"].(map[string]any)
	data := msg["data"].(map[string]string)
	if data["dest"] != "conversation" || data["conv_id"] != "5" || data["event_id"] != "7" || data["category"] != "messages" {
		t.Fatalf("data %v", data)
	}
	an := msg["android"].(map[string]any)["notification"].(map[string]any)
	if an["channel_id"] != "xani_messages" || an["tag"] != "c5" {
		t.Fatalf("android %v", an)
	}
	if _, ok := msg["notification"].(map[string]string)["image"]; ok {
		t.Fatal("brand must not become a big-picture image")
	}
}

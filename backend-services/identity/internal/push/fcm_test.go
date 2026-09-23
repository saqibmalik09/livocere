package push

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeBareServiceAccount(t *testing.T) {
	raw := []byte(`{
		"type":"service_account",
		"project_id":"demo-proj",
		"private_key":"-----BEGIN PRIVATE KEY-----\nABC\n-----END PRIVATE KEY-----\n",
		"client_email":"fcm@demo-proj.iam.gserviceaccount.com"
	}`)
	out, err := NormalizeFCMCredentials(raw)
	if err != nil {
		t.Fatal(err)
	}
	status := DescribeFCMCredentials(out)
	if !status.Configured || status.ProjectID != "demo-proj" || status.Default != "default" {
		t.Fatalf("status = %+v", status)
	}
	sa, err := SelectServiceAccount(out, "")
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(sa, &meta); err != nil {
		t.Fatal(err)
	}
	if meta["project_id"] != "demo-proj" {
		t.Fatalf("sa project = %v", meta["project_id"])
	}
}

func TestNormalizeMultiAccount(t *testing.T) {
	raw := []byte(`{
		"default":"android",
		"accounts":[
			{"id":"android","service_account":{
				"type":"service_account","project_id":"a",
				"private_key":"k","client_email":"a@x"
			}},
			{"id":"ios","service_account":{
				"type":"service_account","project_id":"b",
				"private_key":"k","client_email":"b@x"
			}}
		]
	}`)
	out, err := NormalizeFCMCredentials(raw)
	if err != nil {
		t.Fatal(err)
	}
	sa, err := SelectServiceAccount(out, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sa), `"project_id":"a"`) && !strings.Contains(string(sa), `"project_id": "a"`) {
		// compact marshal may omit spaces
		var meta struct {
			ProjectID string `json:"project_id"`
		}
		_ = json.Unmarshal(sa, &meta)
		if meta.ProjectID != "a" {
			t.Fatalf("default sa = %s", sa)
		}
	}
	sa2, err := SelectServiceAccount(out, "ios")
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal(sa2, &meta)
	if meta.ProjectID != "b" {
		t.Fatalf("ios project = %s", meta.ProjectID)
	}
}

func TestNormalizeRejectsMissingKey(t *testing.T) {
	_, err := NormalizeFCMCredentials([]byte(`{"type":"service_account","project_id":"x"}`))
	if err == nil {
		t.Fatal("expected error")
	}
}

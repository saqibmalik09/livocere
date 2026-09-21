package blob

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestSigV4MatchesAWSVector reproduces the "GET Object" example from the AWS
// Signature Version 4 documentation (examplebucket / test.txt / Range header)
// and checks the signature byte for byte. If this passes, the signer is right
// for every S3-compatible store.
func TestSigV4MatchesAWSVector(t *testing.T) {
	s, err := NewS3(S3Config{
		Endpoint:  "https://s3.amazonaws.com",
		Bucket:    "examplebucket",
		Region:    "us-east-1",
		AccessKey: "AKIAIOSFODNN7EXAMPLE",
		SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC) }

	req, err := s.request(context.Background(), http.MethodGet, "test.txt", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-9")
	s.sign(req, emptyHash)

	got := req.Header.Get("Authorization")
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, " +
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got != want {
		t.Fatalf("authorization mismatch\n got: %s\nwant: %s", got, want)
	}
}

func TestS3PutOpenDeleteAgainstFake(t *testing.T) {
	objects := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=ak/") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/bucket/")
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			objects[key] = b
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if r.URL.Query().Get("list-type") == "2" {
				w.Header().Set("Content-Type", "application/xml")
				_, _ = io.WriteString(w, `<ListBucketResult>`)
				for k := range objects {
					if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
						_, _ = io.WriteString(w, "<Contents><Key>"+k+"</Key></Contents>")
					}
				}
				_, _ = io.WriteString(w, `</ListBucketResult>`)
				return
			}
			b, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	s, err := NewS3(S3Config{Endpoint: srv.URL, Bucket: "bucket", AccessKey: "ak", SecretKey: "sk", PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.Put(ctx, "up/1/0", strings.NewReader("hello"), 5, "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, "up/1/1", strings.NewReader("world"), 5, ""); err != nil {
		t.Fatal(err)
	}
	rc, size, err := s.Open(ctx, "up/1/0")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(b) != "hello" || size != 5 {
		t.Fatalf("got %q (%d)", b, size)
	}
	if _, _, err := s.Open(ctx, "up/9/0"); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := s.DeletePrefix(ctx, "up/1"); err != nil {
		t.Fatal(err)
	}
	if len(objects) != 0 {
		t.Fatalf("prefix delete left %d objects", len(objects))
	}
}

// A shared bucket with a folder prefix: every object lands under it, callers
// never see it, and the ACL splits public renditions from private sources.
func TestS3PrefixAndACL(t *testing.T) {
	type obj struct {
		body string
		acl  string
	}
	objects := map[string]obj{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/bucket/")
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			objects[key] = obj{string(b), r.Header.Get("x-amz-acl")}
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if r.URL.Query().Get("list-type") == "2" {
				w.Header().Set("Content-Type", "application/xml")
				_, _ = io.WriteString(w, `<ListBucketResult>`)
				for k := range objects {
					if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
						_, _ = io.WriteString(w, "<Contents><Key>"+k+"</Key></Contents>")
					}
				}
				_, _ = io.WriteString(w, `</ListBucketResult>`)
				return
			}
			o, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = io.WriteString(w, o.body)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	s, err := NewS3(S3Config{Endpoint: srv.URL, Bucket: "bucket", Prefix: "/xani/", AccessKey: "ak", SecretKey: "sk", PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Put(ctx, "up/7/0", strings.NewReader("part"), 4, ""))
	must(s.Put(ctx, "o/2026/09/7/source.mp4", strings.NewReader("orig"), 4, "video/mp4"))
	must(s.Put(ctx, "v/2026/09/7/720p.mp4", strings.NewReader("play"), 4, "video/mp4"))

	for k, wantACL := range map[string]string{
		"xani/up/7/0":                 "", // default private — no ACL header
		"xani/o/2026/09/7/source.mp4": "",
		"xani/v/2026/09/7/720p.mp4":   "public-read",
	} {
		o, ok := objects[k]
		if !ok {
			t.Fatalf("object %q not stored under the prefix; have %v", k, keysOf(objects))
		}
		if o.acl != wantACL {
			t.Errorf("%s acl = %q, want %q", k, o.acl, wantACL)
		}
	}

	rc, _, err := s.Open(ctx, "v/2026/09/7/720p.mp4")
	must(err)
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(b) != "play" {
		t.Fatalf("open through prefix got %q", b)
	}

	must(s.DeletePrefix(ctx, "up/7"))
	if _, ok := objects["xani/up/7/0"]; ok {
		t.Fatal("prefix delete missed the staging part")
	}
	if len(objects) != 2 {
		t.Fatalf("prefix delete touched other objects: %v", keysOf(objects))
	}

	if _, err := NewS3(S3Config{Endpoint: srv.URL, Bucket: "b", Prefix: "../x", AccessKey: "a", SecretKey: "s"}); err == nil {
		t.Fatal("traversal prefix accepted")
	}
}

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestValidKey(t *testing.T) {
	good := []string{"m/2026/09/1/720p.mp4", "up/12/0", "a"}
	bad := []string{"", "/abs", "../x", "a//b", "a/./b", "A/upper", "sp ace", "http://x"}
	for _, k := range good {
		if !ValidKey(k) {
			t.Errorf("%q should be valid", k)
		}
	}
	for _, k := range bad {
		if ValidKey(k) {
			t.Errorf("%q should be invalid", k)
		}
	}
}

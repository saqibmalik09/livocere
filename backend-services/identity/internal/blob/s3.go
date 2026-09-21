package blob

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// S3 talks to any S3-compatible object store with AWS Signature V4: MinIO on
// the droplet, DigitalOcean Spaces, Cloudflare R2, or AWS itself. It is a
// deliberate ~300 lines instead of an SDK: the pipeline needs four verbs, and
// the signer is checked against the published AWS test vector in s3_test.go.
type S3 struct {
	endpoint  *url.URL // scheme + host, e.g. https://nyc3.digitaloceanspaces.com
	bucket    string
	prefix    string // "xani/" — folder inside a shared bucket; "" for the root
	region    string
	accessKey string
	secretKey string
	pathStyle bool
	client    *http.Client
	now       func() time.Time
}

// S3Config is read from env by the caller.
type S3Config struct {
	Endpoint  string // https://host[:port]
	Bucket    string
	// Prefix is a folder inside the bucket ("xani") when one bucket is shared
	// between apps. Keys stay relative everywhere else; only this driver sees it,
	// and MEDIA_PUBLIC_BASE must end with the same folder.
	Prefix    string
	Region    string // "us-east-1" for MinIO/R2/Spaces unless told otherwise
	AccessKey string
	SecretKey string
	// PathStyle uses endpoint/bucket/key (MinIO default) instead of
	// bucket.endpoint/key (AWS / Spaces default). Either works for both.
	PathStyle bool
}

// NewS3 validates the config; it does not call the network.
func NewS3(cfg S3Config) (*S3, error) {
	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("blob s3: endpoint, bucket, access key and secret key are required")
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("blob s3: endpoint must be http(s)://host[:port]")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	prefix := strings.Trim(cfg.Prefix, "/")
	if prefix != "" {
		if !ValidKey(prefix) {
			return nil, fmt.Errorf("blob s3: invalid prefix %q", cfg.Prefix)
		}
		prefix += "/"
	}
	return &S3{
		endpoint:  &url.URL{Scheme: u.Scheme, Host: u.Host},
		bucket:    cfg.Bucket,
		prefix:    prefix,
		region:    cfg.Region,
		accessKey: cfg.AccessKey,
		secretKey: cfg.SecretKey,
		pathStyle: cfg.PathStyle,
		client: &http.Client{
			// Per-request deadlines come from ctx; this is the backstop for a
			// multi-hundred-MB original.
			Timeout: 15 * time.Minute,
			Transport: &http.Transport{
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 64,
				IdleConnTimeout:     90 * time.Second,
				ForceAttemptHTTP2:   true,
			},
		},
		now: time.Now,
	}, nil
}

const unsignedPayload = "UNSIGNED-PAYLOAD"

// Put streams the body with an unsigned payload hash so large originals are
// not read twice. Transport security is the TLS connection.
func (s *S3) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	if !ValidKey(key) {
		return fmt.Errorf("blob: invalid key %q", key)
	}
	req, err := s.request(ctx, http.MethodPut, key, nil, io.NopCloser(io.LimitReader(r, size)))
	if err != nil {
		return err
	}
	req.ContentLength = size
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)
	// Spaces defaults to private when no ACL is sent. Only public renditions
	// need an ACL: staging (up/) and originals (o/) stay private so the CDN
	// never serves a source file. Avoid sending x-amz-acl=private — some Spaces
	// settings reject explicit ACL headers even for private objects.
	if !strings.HasPrefix(key, "up/") && !strings.HasPrefix(key, "o/") {
		req.Header.Set("x-amz-acl", "public-read")
		req.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	s.sign(req, unsignedPayload)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer drain(resp)
	if resp.StatusCode/100 != 2 {
		return s3Error("put", key, resp)
	}
	return nil
}

// Open streams an object.
func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if !ValidKey(key) {
		return nil, 0, fmt.Errorf("blob: invalid key %q", key)
	}
	req, err := s.request(ctx, http.MethodGet, key, nil, nil)
	if err != nil {
		return nil, 0, err
	}
	s.sign(req, emptyHash)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusNotFound {
		drain(resp)
		return nil, 0, ErrNotFound
	}
	if resp.StatusCode/100 != 2 {
		defer drain(resp)
		return nil, 0, s3Error("get", key, resp)
	}
	return resp.Body, resp.ContentLength, nil
}

// Delete removes one object.
func (s *S3) Delete(ctx context.Context, key string) error {
	if !ValidKey(key) {
		return fmt.Errorf("blob: invalid key %q", key)
	}
	req, err := s.request(ctx, http.MethodDelete, key, nil, nil)
	if err != nil {
		return err
	}
	s.sign(req, emptyHash)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer drain(resp)
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusNotFound {
		return s3Error("delete", key, resp)
	}
	return nil
}

// DeletePrefix lists and deletes. Staging prefixes hold at most a few hundred
// parts, so per-object deletes are fine and need no XML body.
func (s *S3) DeletePrefix(ctx context.Context, prefix string) error {
	prefix = strings.TrimSuffix(prefix, "/") + "/"
	if prefix == "/" || !ValidKey(strings.TrimSuffix(prefix, "/")) {
		return fmt.Errorf("blob: refusing to delete prefix %q", prefix)
	}
	token := ""
	for {
		keys, next, err := s.list(ctx, prefix, token)
		if err != nil {
			return err
		}
		for _, k := range keys {
			if err := s.Delete(ctx, k); err != nil {
				return err
			}
		}
		if next == "" {
			return nil
		}
		token = next
	}
}

func (s *S3) list(ctx context.Context, prefix, token string) ([]string, string, error) {
	q := url.Values{}
	q.Set("list-type", "2")
	q.Set("prefix", s.prefix+prefix)
	q.Set("max-keys", "1000")
	if token != "" {
		q.Set("continuation-token", token)
	}
	req, err := s.request(ctx, http.MethodGet, "", q, nil)
	if err != nil {
		return nil, "", err
	}
	s.sign(req, emptyHash)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer drain(resp)
	if resp.StatusCode/100 != 2 {
		return nil, "", s3Error("list", prefix, resp)
	}
	var out struct {
		Contents []struct {
			Key string `xml:"Key"`
		} `xml:"Contents"`
		Next string `xml:"NextContinuationToken"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return nil, "", fmt.Errorf("blob s3: list decode: %w", err)
	}
	keys := make([]string, 0, len(out.Contents))
	for _, c := range out.Contents {
		// The bucket returns full keys; callers only ever see relative ones.
		keys = append(keys, strings.TrimPrefix(c.Key, s.prefix))
	}
	return keys, out.Next, nil
}

// request builds the URL for a key in either addressing style. The folder
// prefix is applied here and nowhere else, so every caller keeps relative keys.
func (s *S3) request(ctx context.Context, method, key string, q url.Values, body io.ReadCloser) (*http.Request, error) {
	if key != "" {
		key = s.prefix + key
	}
	u := *s.endpoint
	if s.pathStyle {
		u.Path = "/" + s.bucket
		if key != "" {
			u.Path += "/" + key
		}
	} else {
		u.Host = s.bucket + "." + u.Host
		u.Path = "/" + key
	}
	u.RawPath = uriEncodePath(u.Path)
	if q != nil {
		u.RawQuery = canonicalQuery(q)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	return req, nil
}

// ─── Signature V4 ────────────────────────────────────────────────────────────

var emptyHash = hex.EncodeToString(sha256.New().Sum(nil))

// sign adds x-amz-date, x-amz-content-sha256 and Authorization.
func (s *S3) sign(req *http.Request, payloadHash string) {
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("Host", req.URL.Host)

	// Canonical headers: lowercase names, trimmed values, sorted.
	names := []string{"host"}
	values := map[string]string{"host": req.URL.Host}
	for k, v := range req.Header {
		lk := strings.ToLower(k)
		if lk == "host" || lk == "authorization" || lk == "user-agent" || lk == "content-length" {
			continue
		}
		if lk == "content-type" || strings.HasPrefix(lk, "x-amz-") || lk == "range" || lk == "cache-control" {
			names = append(names, lk)
			values[lk] = strings.Join(trimAll(v), ",")
		}
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, n := range names {
		canonHeaders.WriteString(n)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(values[n])
		canonHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(names, ";")

	canonicalURI := req.URL.RawPath
	if canonicalURI == "" {
		canonicalURI = uriEncodePath(req.URL.Path)
	}
	canonical := strings.Join([]string{
		req.Method,
		canonicalURI,
		req.URL.RawQuery,
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := date + "/" + s.region + "/s3/aws4_request"
	toSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hexSHA256([]byte(canonical)),
	}, "\n")

	k := hmacSHA256([]byte("AWS4"+s.secretKey), []byte(date))
	k = hmacSHA256(k, []byte(s.region))
	k = hmacSHA256(k, []byte("s3"))
	k = hmacSHA256(k, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256(k, []byte(toSign)))

	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, scope, signedHeaders, sig,
	))
}

func trimAll(v []string) []string {
	out := make([]string, len(v))
	for i, s := range v {
		out[i] = strings.Join(strings.Fields(s), " ")
	}
	return out
}

func hexSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}

// uriEncodePath applies AWS URI encoding to each path segment: everything but
// unreserved characters is percent-encoded, and '/' is kept.
func uriEncodePath(p string) string {
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		segs[i] = awsEscape(seg)
	}
	return strings.Join(segs, "/")
}

// canonicalQuery sorts keys and encodes with AWS rules (space → %20, not '+').
func canonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			if b.Len() > 0 {
				b.WriteByte('&')
			}
			b.WriteString(awsEscape(k))
			b.WriteByte('=')
			b.WriteString(awsEscape(v))
		}
	}
	return b.String()
}

func awsEscape(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&15])
		}
	}
	return b.String()
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
}

func s3Error(op, key string, resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<10))
	code := ""
	var parsed struct {
		Code string `xml:"Code"`
	}
	if xml.Unmarshal(body, &parsed) == nil {
		code = parsed.Code
	}
	return fmt.Errorf("blob s3: %s %s: HTTP %s %s", op, key, strconv.Itoa(resp.StatusCode), code)
}

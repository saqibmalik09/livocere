package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// dmPrefix is the storage namespace for chat attachments: never under `m/`
// (posts) or `av/` (avatars), so nothing in a private conversation is one
// query away from a public surface.
const dmPrefix = "dm"

// attachments moves one chat file from the request body to object storage.
//
// Pictures are re-encoded inline — a photo sent to a stranger must not carry
// the sender's GPS, and a 12 MP still is bytes the receiver never sees. Video,
// voice and documents are stored as sent, bounded by size: a chat clip plays
// from the phone's own encode, and transcoding it would trade seconds of the
// sender's wait for nothing the receiver can see.
type attachments struct {
	blob   blob.Store
	tools  media.Tools
	work   string
	limits Limits
	images bool
}

func newAttachments(b blob.Store, tools media.Tools, work string, limits Limits) *attachments {
	if work == "" {
		work = filepath.Join(os.TempDir(), "xani-chat")
	}
	_ = os.MkdirAll(work, 0o755)
	return &attachments{blob: b, tools: tools, work: work, limits: limits, images: tools.Available() == nil}
}

// stored is what the message row records about the file.
type stored struct {
	Key   string
	Mime  string
	Bytes int64
	Name  string
	Ms    int32
}

var mimeExt = map[string]string{
	"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/heic": "heic", "image/heif": "heif", "image/gif": "gif",
	"video/mp4": "mp4", "video/quicktime": "mov", "video/webm": "webm", "video/3gpp": "3gp",
	"audio/mp4": "m4a", "audio/aac": "aac", "audio/mpeg": "mp3", "audio/ogg": "ogg", "audio/webm": "weba", "audio/3gpp": "3ga", "audio/amr": "amr",
	"application/pdf": "pdf", "application/zip": "zip", "text/plain": "txt", "text/csv": "csv", "text/vcard": "vcf",
	"application/msword": "doc", "application/vnd.openxmlformats-officedocument.wordprocessingml.document": "docx",
	"application/vnd.ms-excel": "xls", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "xlsx",
	"application/vnd.ms-powerpoint": "ppt", "application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
	"application/octet-stream": "bin",
}

// put spools the body, re-encodes pictures, and stores the file under an
// unguessable key. `declared` is Content-Length, checked against the limit
// before a byte is read.
func (a *attachments) put(ctx context.Context, convID int64, kind int16, mime, name string, ms int32, declared int64, body io.Reader) (stored, error) {
	mime = normalizeMime(mime)
	if mime == "" {
		mime = "application/octet-stream"
	}
	limit := a.limits.MaxMediaBytes
	if kind == store.MsgImage {
		limit = a.limits.MaxImageBytes
	}
	if declared > limit {
		return stored{}, httpx.E(http.StatusRequestEntityTooLarge, "file_too_large",
			fmt.Sprintf("Files can be up to %d MB.", limit>>20))
	}
	switch kind {
	case store.MsgImage:
		if !strings.HasPrefix(mime, "image/") {
			return stored{}, httpx.E(http.StatusUnsupportedMediaType, "invalid_image", "That is not a picture.")
		}
	case store.MsgVideo:
		if !strings.HasPrefix(mime, "video/") {
			return stored{}, httpx.E(http.StatusUnsupportedMediaType, "invalid_video", "That is not a video.")
		}
	case store.MsgVoice:
		if !strings.HasPrefix(mime, "audio/") && mime != "video/mp4" {
			return stored{}, httpx.E(http.StatusUnsupportedMediaType, "invalid_audio", "That is not a voice note.")
		}
	}

	dir, err := os.MkdirTemp(a.work, fmt.Sprintf("c%d-", convID))
	if err != nil {
		return stored{}, err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "source")
	n, err := spool(body, src, limit)
	if err != nil {
		return stored{}, err
	}

	path, size, outMime := src, n, mime
	if kind == store.MsgImage && a.images && mime != "image/gif" {
		probe, err := a.tools.Probe(ctx, src)
		if err != nil || probe.Width <= 0 {
			return stored{}, httpx.E(http.StatusUnprocessableEntity, "invalid_image", "That file could not be read as a picture.")
		}
		out, err := a.tools.ProcessChatImage(ctx, src, dir, probe)
		if err != nil {
			if ctx.Err() != nil {
				return stored{}, ctx.Err()
			}
			return stored{}, httpx.E(http.StatusUnprocessableEntity, "invalid_image", "That picture could not be processed.")
		}
		path, outMime = out.Path, out.Mime
		if info, err := os.Stat(path); err == nil {
			size = info.Size()
		}
	}

	ext := mimeExt[outMime]
	if ext == "" {
		ext = "bin"
	}
	key := fmt.Sprintf("%s/%d/%s.%s", dmPrefix, convID, nonce(), ext)
	if !blob.ValidKey(key) {
		return stored{}, fmt.Errorf("chat: built an invalid key %q", key)
	}
	f, err := os.Open(path)
	if err != nil {
		return stored{}, err
	}
	defer f.Close()
	if err := a.blob.Put(ctx, key, f, size, outMime); err != nil {
		return stored{}, httpx.E(http.StatusServiceUnavailable, "storage_unavailable", "File storage is unavailable. Try again.")
	}
	name = strings.TrimSpace(name)
	if len(name) > 200 {
		name = name[:200]
	}
	return stored{Key: key, Mime: outMime, Bytes: size, Name: name, Ms: ms}, nil
}

// nonce is 96 bits of randomness in the key: a conversation id alone must not
// let anyone enumerate its pictures.
func nonce() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func spool(body io.Reader, dst string, limit int64) (int64, error) {
	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(body, limit+1))
	if err != nil {
		return 0, err
	}
	if n > limit {
		return 0, httpx.E(http.StatusRequestEntityTooLarge, "file_too_large",
			fmt.Sprintf("Files can be up to %d MB.", limit>>20))
	}
	if n == 0 {
		return 0, httpx.E(http.StatusUnprocessableEntity, "empty_file", "No file was sent.")
	}
	return n, f.Sync()
}

func normalizeMime(mime string) string {
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	return strings.ToLower(strings.TrimSpace(mime))
}

// SendMedia stores the file and appends the message in one call: one round
// trip from the phone, idempotent on client id (a retry after a lost ack finds
// the message and never uploads twice).
func (s *Service) SendMedia(ctx context.Context, userID, convID int64, in SendInput, mime, name string, ms int32, declared int64, body io.Reader) (SendResult, error) {
	kind, ok := kindCodes[strings.ToLower(strings.TrimSpace(in.Kind))]
	if !ok || (kind != store.MsgImage && kind != store.MsgVideo && kind != store.MsgVoice && kind != store.MsgDocument) {
		return SendResult{}, httpx.E(http.StatusUnprocessableEntity, "invalid_kind", "That attachment type is not supported.")
	}
	in.ClientID = strings.TrimSpace(in.ClientID)
	if in.ClientID == "" || len(in.ClientID) > 64 {
		return SendResult{}, httpx.E(http.StatusUnprocessableEntity, "invalid_client_id", "Each message needs a client id.")
	}
	// Membership and blocks first, before any byte is spooled.
	conv, err := s.st.GetConversation(ctx, userID, convID)
	if err != nil {
		return SendResult{}, mapErr(err)
	}
	if conv.PeerID != 0 {
		blocked, err := s.st.Blocked(ctx, userID, conv.PeerID)
		if err != nil {
			return SendResult{}, mapErr(err)
		}
		if blocked {
			return SendResult{}, httpx.E(http.StatusForbidden, "blocked", "You cannot message this account.")
		}
	}
	// The retry case: the row exists, so answer without touching storage.
	if m, err := s.st.MessageByClientID(ctx, userID, in.ClientID); err == nil {
		views, err := s.views(ctx, userID, []store.Conversation{conv})
		if err != nil {
			return SendResult{}, err
		}
		return SendResult{Message: messageView(m, nil), Conversation: views[0]}, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return SendResult{}, mapErr(err)
	}
	st, err := s.media.put(ctx, convID, kind, mime, name, ms, declared, body)
	if err != nil {
		return SendResult{}, err
	}
	in.MediaKey, in.MediaMime, in.MediaBytes, in.MediaName, in.MediaMs = st.Key, st.Mime, st.Bytes, st.Name, st.Ms
	res, err := s.Send(ctx, userID, convID, in)
	if err != nil {
		// The file is orphaned; drop it rather than leak it.
		go func() { _ = s.blob.Delete(context.Background(), st.Key) }()
		return SendResult{}, err
	}
	return res, nil
}

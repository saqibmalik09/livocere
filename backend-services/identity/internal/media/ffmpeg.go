package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Probe is what ffprobe told us about a source, after rotation is applied so
// Width/Height are what a viewer sees.
type Probe struct {
	Width      int32
	Height     int32
	DurationMs int32
	HasAudio   bool
	HasVideo   bool
	VideoCodec string
	Bitrate    int32 // kbit/s, 0 if unknown
	Bytes      int64
}

// Tools wraps the two binaries. Paths come from config so a build with a
// static ffmpeg in /opt works the same as the distro package.
type Tools struct {
	FFmpeg  string
	FFprobe string
	Threads int    // per-process cap; the worker pool is the other bulkhead
	Preset  string // libx264 preset
}

// Available checks both binaries exist. Called once at boot so a droplet
// missing ffmpeg fails loudly in the log instead of failing every upload.
func (t Tools) Available() error {
	if _, err := exec.LookPath(t.FFmpeg); err != nil {
		return fmt.Errorf("ffmpeg not found at %q: %w", t.FFmpeg, err)
	}
	if _, err := exec.LookPath(t.FFprobe); err != nil {
		return fmt.Errorf("ffprobe not found at %q: %w", t.FFprobe, err)
	}
	return nil
}

// Probe reads container and stream facts. Bounded: a hostile file that hangs
// the demuxer is killed by the context.
func (t Tools) Probe(ctx context.Context, path string) (Probe, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, t.FFprobe,
		"-v", "error",
		"-print_format", "json",
		"-show_entries", "stream=codec_type,codec_name,width,height,duration,bit_rate:stream_tags=rotate:stream_side_data=rotation:format=duration,size,bit_rate",
		path,
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return Probe{}, fmt.Errorf("ffprobe: %w", err)
	}
	var raw struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int32  `json:"width"`
			Height    int32  `json:"height"`
			Duration  string `json:"duration"`
			BitRate   string `json:"bit_rate"`
			Tags      struct {
				Rotate string `json:"rotate"`
			} `json:"tags"`
			SideData []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			Size     string `json:"size"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		return Probe{}, fmt.Errorf("ffprobe: unreadable output")
	}
	var p Probe
	for _, s := range raw.Streams {
		switch s.CodecType {
		case "video":
			if p.HasVideo {
				continue // first video stream wins (cover art streams come later)
			}
			p.HasVideo = true
			p.VideoCodec = s.CodecName
			p.Width, p.Height = s.Width, s.Height
			rot := 0
			if s.Tags.Rotate != "" {
				rot, _ = strconv.Atoi(s.Tags.Rotate)
			}
			for _, sd := range s.SideData {
				if sd.Rotation != 0 {
					rot = int(sd.Rotation)
				}
			}
			if rot%180 != 0 {
				p.Width, p.Height = p.Height, p.Width
			}
			if p.DurationMs == 0 {
				p.DurationMs = seconds(s.Duration)
			}
			if br, err := strconv.Atoi(s.BitRate); err == nil {
				p.Bitrate = int32(br / 1000)
			}
		case "audio":
			p.HasAudio = true
		}
	}
	if d := seconds(raw.Format.Duration); d > 0 {
		p.DurationMs = d
	}
	if p.Bitrate == 0 {
		if br, err := strconv.Atoi(raw.Format.BitRate); err == nil {
			p.Bitrate = int32(br / 1000)
		}
	}
	p.Bytes, _ = strconv.ParseInt(raw.Format.Size, 10, 64)
	if !p.HasVideo || p.Width <= 0 || p.Height <= 0 {
		return p, errors.New("no decodable picture in file")
	}
	return p, nil
}

func seconds(s string) int32 {
	if s == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return int32(f*1000 + 0.5)
}

// Rung is one step of the video ladder. Short is the target shorter side so a
// 9:16 phone video and a 16:9 landscape one land on the same ladder.
type Rung struct {
	Name    string
	Short   int32
	Maxrate int32 // kbit/s video
	Audio   int32 // kbit/s
}

// ladder is ordered top-down. Never upscaled: rungs above the source's shorter
// side are skipped, and the top emitted rung is capped at the source size.
var ladder = []Rung{
	{"1080p", 1080, 6000, 128},
	{"720p", 720, 3000, 128},
	{"480p", 480, 1500, 96},
	{"360p", 360, 800, 96},
	{"240p", 240, 400, 64},
	{"144p", 144, 200, 48},
}

// Output is one file the pipeline wrote to the work dir.
type Output struct {
	Name    string
	Path    string
	Mime    string
	Width   int32
	Height  int32
	Bitrate int32
}

// TranscodeVideo decodes once and encodes every rung, the audio-only track,
// the 5-second preview, the poster and the thumbnail in a single ffmpeg run.
// One decode for N encodes is the difference between minutes and tens of
// minutes on a ten-minute source.
func (t Tools) TranscodeVideo(ctx context.Context, src string, p Probe, work string) ([]Output, error) {
	rungs := pickRungs(p)
	if len(rungs) == 0 {
		return nil, errors.New("source too small to encode")
	}
	landscape := p.Width > p.Height

	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-threads", strconv.Itoa(max(1, t.Threads)),
		"-i", src,
	}

	// One split feeds every rung so the decoder runs once.
	var fc strings.Builder
	fmt.Fprintf(&fc, "[0:v]split=%d", len(rungs)+1)
	for i := range rungs {
		fmt.Fprintf(&fc, "[s%d]", i)
	}
	fc.WriteString("[sp];")
	for i, r := range rungs {
		w, h := dims(p, r.Short, landscape)
		fmt.Fprintf(&fc, "[s%d]scale=%d:%d:flags=lanczos,format=yuv420p[v%d];", i, w, h, i)
	}
	// Preview uses the 480 rung geometry (or the top rung if smaller).
	pw, ph := dims(p, min(480, rungs[0].Short), landscape)
	fmt.Fprintf(&fc, "[sp]scale=%d:%d:flags=lanczos,format=yuv420p[vp]", pw, ph)
	args = append(args, "-filter_complex", fc.String())

	var outs []Output
	preset := t.Preset
	if preset == "" {
		preset = "veryfast"
	}
	for i, r := range rungs {
		w, h := dims(p, r.Short, landscape)
		path := filepath.Join(work, r.Name+".mp4")
		args = append(args,
			"-map", fmt.Sprintf("[v%d]", i),
			"-c:v", "libx264", "-preset", preset, "-profile:v", "high", "-level", "4.1",
			"-crf", "23", "-maxrate", fmt.Sprintf("%dk", r.Maxrate), "-bufsize", fmt.Sprintf("%dk", r.Maxrate*2),
			"-g", "60", "-keyint_min", "60", "-sc_threshold", "0", // 2s GOP at 30fps: seek + ABR friendly
			"-movflags", "+faststart", // moov first: first frame before the download ends
			"-map_metadata", "-1",
		)
		if p.HasAudio {
			args = append(args, "-map", "0:a:0", "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", r.Audio), "-ac", "2")
		}
		args = append(args, "-f", "mp4", path)
		outs = append(outs, Output{Name: r.Name, Path: path, Mime: "video/mp4", Width: w, Height: h, Bitrate: r.Maxrate + r.Audio})
	}

	// Preview: first 5 seconds, small, for instant feed start while the chosen
	// rung is still arriving.
	previewPath := filepath.Join(work, "preview.mp4")
	args = append(args,
		"-map", "[vp]", "-t", "5",
		"-c:v", "libx264", "-preset", preset, "-profile:v", "main",
		"-crf", "26", "-maxrate", "700k", "-bufsize", "1400k",
		"-g", "30", "-keyint_min", "30", "-sc_threshold", "0",
		"-movflags", "+faststart", "-map_metadata", "-1",
	)
	if p.HasAudio {
		args = append(args, "-map", "0:a:0", "-c:a", "aac", "-b:a", "64k", "-ac", "2")
	}
	args = append(args, "-f", "mp4", previewPath)
	outs = append(outs, Output{Name: "preview", Path: previewPath, Mime: "video/mp4", Width: pw, Height: ph, Bitrate: 764})

	if p.HasAudio {
		audioPath := filepath.Join(work, "audio.m4a")
		args = append(args, "-map", "0:a:0", "-vn", "-c:a", "aac", "-b:a", "64k", "-ac", "2",
			"-movflags", "+faststart", "-map_metadata", "-1", "-f", "mp4", audioPath)
		outs = append(outs, Output{Name: "audio", Path: audioPath, Mime: "audio/mp4", Bitrate: 64})
	}

	if err := t.run(ctx, args, 45*time.Minute); err != nil {
		return nil, err
	}

	// Stills come from the first rung's output so the poster matches what the
	// viewer will see, sampled just after the start to skip black lead-in.
	at := "0.5"
	if p.DurationMs < 1200 {
		at = "0"
	}
	posterW, posterH := dims(p, min(720, rungs[0].Short), landscape)
	poster := filepath.Join(work, "poster.jpg")
	if err := t.run(ctx, []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-ss", at, "-i", outs[0].Path, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", posterW, posterH),
		"-q:v", "3", "-map_metadata", "-1", poster,
	}, 2*time.Minute); err != nil {
		return nil, err
	}
	outs = append(outs, Output{Name: "poster", Path: poster, Mime: "image/jpeg", Width: posterW, Height: posterH})

	thumbW, thumbH := dims(p, min(270, rungs[0].Short), landscape)
	thumb := filepath.Join(work, "thumb.webp")
	if err := t.run(ctx, []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", poster, "-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", thumbW, thumbH),
		"-c:v", "libwebp", "-quality", "80", "-map_metadata", "-1", thumb,
	}, time.Minute); err != nil {
		return nil, err
	}
	outs = append(outs, Output{Name: "thumb", Path: thumb, Mime: "image/webp", Width: thumbW, Height: thumbH})
	return outs, nil
}

// imageSizes are the still-image renditions by shorter side.
var imageSizes = []struct {
	Name  string
	Short int32
	Mime  string
}{
	{"full", 1080, "image/jpeg"},
	{"md", 540, "image/webp"},
	{"thumb", 270, "image/webp"},
}

// ProcessImage re-encodes to strip metadata (GPS, device) and produces the
// three sizes the app uses. Never upscales.
func (t Tools) ProcessImage(ctx context.Context, src string, p Probe, work string) ([]Output, error) {
	landscape := p.Width > p.Height
	var outs []Output
	for _, s := range imageSizes {
		short := min(s.Short, min(p.Width, p.Height))
		w, h := dims(p, short, landscape)
		ext := "jpg"
		args := []string{
			"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
			"-i", src, "-frames:v", "1",
			"-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", w, h),
			"-map_metadata", "-1",
		}
		if s.Mime == "image/webp" {
			ext = "webp"
			args = append(args, "-c:v", "libwebp", "-quality", "82")
		} else {
			args = append(args, "-q:v", "3", "-pix_fmt", "yuvj420p")
		}
		path := filepath.Join(work, s.Name+"."+ext)
		args = append(args, path)
		if err := t.run(ctx, args, 2*time.Minute); err != nil {
			return nil, err
		}
		outs = append(outs, Output{Name: s.Name, Path: path, Mime: s.Mime, Width: w, Height: h})
	}
	return outs, nil
}

// AvatarEdge is the one size a profile picture is stored at.
//
// Every surface that shows an avatar asks for a smaller edge than this (a list
// row wants ~140px, the profile header ~300px) and both clients downsample on
// decode, so one square at 512 is sharp everywhere and still small enough to
// arrive with a feed card. One object also means one key in `avatar_url`: the
// wire contract for an avatar stays a single URL.
const AvatarEdge = 512

// ProcessAvatar makes the stored profile picture: centre-cropped to a square,
// scaled to [AvatarEdge], re-encoded to strip metadata (a selfie carries GPS
// and device model), and never upscaled past the source.
//
// Re-encoding is not optional. It is what guarantees the bytes the CDN serves
// publicly are an image and nothing else, whatever the client uploaded.
func (t Tools) ProcessAvatar(ctx context.Context, src, work string, p Probe) (Output, error) {
	edge := min(int32(AvatarEdge), min(p.Width, p.Height))
	if edge <= 0 {
		return Output{}, fmt.Errorf("avatar has no dimensions")
	}
	path := filepath.Join(work, "a.jpg")
	// crop=min(iw,ih) both ways takes the largest centred square ffmpeg can cut
	// without letterboxing, whatever the phone handed us.
	if err := t.run(ctx, []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", src, "-frames:v", "1",
		"-vf", fmt.Sprintf("crop='min(iw,ih)':'min(iw,ih)',scale=%d:%d:flags=lanczos", edge, edge),
		"-q:v", "3", "-pix_fmt", "yuvj420p", "-map_metadata", "-1",
		path,
	}, time.Minute); err != nil {
		return Output{}, err
	}
	return Output{Name: "a", Path: path, Mime: "image/jpeg", Width: edge, Height: edge}, nil
}

// LiveCoverW/H is the one size a live cover is stored at: the listing card is
// a 3:4 portrait, and 540×720 is sharp on a two-column grid at 3× density
// while staying ~60 KB — a card that shows up with the list, not after it.
const (
	LiveCoverW = 540
	LiveCoverH = 720
)

// ProcessLiveCover makes the stored live cover: centre-cropped to 3:4, scaled
// to [LiveCoverW]×[LiveCoverH] (never upscaled past the source), metadata
// stripped, re-encoded so the CDN serves an image and nothing else.
func (t Tools) ProcessLiveCover(ctx context.Context, src, work string, p Probe) (Output, error) {
	if p.Width <= 0 || p.Height <= 0 {
		return Output{}, fmt.Errorf("cover has no dimensions")
	}
	// Largest centred 3:4 window that fits the source.
	cw, ch := p.Width, p.Height
	if cw*4 > ch*3 {
		cw = ch * 3 / 4
	} else {
		ch = cw * 4 / 3
	}
	w, h := int32(LiveCoverW), int32(LiveCoverH)
	if cw < w {
		w, h = cw&^1, (cw*4/3)&^1
	}
	path := filepath.Join(work, "c.jpg")
	if err := t.run(ctx, []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", src, "-frames:v", "1",
		"-vf", fmt.Sprintf("crop=%d:%d,scale=%d:%d:flags=lanczos", cw, ch, w, h),
		"-q:v", "4", "-pix_fmt", "yuvj420p", "-map_metadata", "-1",
		path,
	}, time.Minute); err != nil {
		return Output{}, err
	}
	return Output{Name: "c", Path: path, Mime: "image/jpeg", Width: w, Height: h}, nil
}

// LiveBgEdge is the longest side of an audio-room photo backdrop. A phone
// screen is under that; anything larger is bytes every viewer pays for.
const LiveBgEdge = 1280

// ProcessLiveBg makes the stored audio-room backdrop: longest side capped,
// never cropped (the device paints Cover), never upscaled, metadata stripped
// so a photo from the camera roll does not leak GPS onto every viewer.
func (t Tools) ProcessLiveBg(ctx context.Context, src, work string, p Probe) (Output, error) {
	if p.Width <= 0 || p.Height <= 0 {
		return Output{}, fmt.Errorf("background has no dimensions")
	}
	w, h := p.Width, p.Height
	if long := max(w, h); long > LiveBgEdge {
		scale := float64(LiveBgEdge) / float64(long)
		w = max(2, int32(float64(w)*scale)) &^ 1
		h = max(2, int32(float64(h)*scale)) &^ 1
	}
	path := filepath.Join(work, "b.jpg")
	if err := t.run(ctx, []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", src, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", w, h),
		"-q:v", "4", "-pix_fmt", "yuvj420p", "-map_metadata", "-1",
		path,
	}, time.Minute); err != nil {
		return Output{}, err
	}
	return Output{Name: "b", Path: path, Mime: "image/jpeg", Width: w, Height: h}, nil
}

// ChatImageEdge bounds a picture sent in a chat. A phone screen is under 1600
// px on its long side; anything larger is bytes the receiver pays for and
// never sees.
const ChatImageEdge = 1600

// ProcessChatImage re-encodes a picture for a message: longest side capped at
// [ChatImageEdge], never upscaled, metadata stripped (a photo sent to a
// stranger must not carry the sender's GPS), orientation baked in.
func (t Tools) ProcessChatImage(ctx context.Context, src, work string, p Probe) (Output, error) {
	if p.Width <= 0 || p.Height <= 0 {
		return Output{}, fmt.Errorf("image has no dimensions")
	}
	w, h := p.Width, p.Height
	if long := max(w, h); long > ChatImageEdge {
		scale := float64(ChatImageEdge) / float64(long)
		w = max(2, int32(float64(w)*scale)) &^ 1
		h = max(2, int32(float64(h)*scale)) &^ 1
	}
	path := filepath.Join(work, "i.jpg")
	if err := t.run(ctx, []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", src, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", w, h),
		"-q:v", "4", "-pix_fmt", "yuvj420p", "-map_metadata", "-1",
		path,
	}, time.Minute); err != nil {
		return Output{}, err
	}
	return Output{Name: "i", Path: path, Mime: "image/jpeg", Width: w, Height: h}, nil
}

func (t Tools) run(ctx context.Context, args []string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, t.FFmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = nil
	// ffmpeg ignores SIGKILL-less cancellation politely; the context kills it.
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 400 {
			msg = msg[len(msg)-400:]
		}
		if ctx.Err() != nil {
			return fmt.Errorf("ffmpeg: %w", ctx.Err())
		}
		return fmt.Errorf("ffmpeg: %v: %s", err, msg)
	}
	return nil
}

// pickRungs drops rungs the source cannot fill and caps the top rung at the
// source size so nothing is upscaled.
func pickRungs(p Probe) []Rung {
	short := min(p.Width, p.Height)
	var out []Rung
	for _, r := range ladder {
		if r.Short <= short {
			out = append(out, r)
		}
	}
	if len(out) == 0 && short >= 64 {
		// Tiny source: one rung at its own size.
		out = append(out, Rung{Name: "144p", Short: short, Maxrate: 200, Audio: 48})
	}
	return out
}

// dims scales so the shorter side is `short`, keeps aspect, and rounds to even
// numbers (yuv420p needs even dimensions).
func dims(p Probe, short int32, landscape bool) (int32, int32) {
	var w, h int64
	if landscape {
		h = int64(short)
		w = int64(p.Width) * h / int64(p.Height)
	} else {
		w = int64(short)
		h = int64(p.Height) * w / int64(p.Width)
	}
	w &^= 1
	h &^= 1
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	return int32(w), int32(h)
}

// fileSize is a helper for renditions.
func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

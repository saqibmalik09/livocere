// Package config bootstraps the identity service from environment variables.
// Env only bootstraps process-level facts (DB address, keys, cell identity).
// Product configuration (app name, device limits, provider client IDs) lives
// in app_settings and is dashboard-editable at runtime.
package config

import (
	"errors"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// Config is the process configuration.
type Config struct {
	Addr       string // listen address, e.g. ":8081"
	DBURL      string // postgres://...
	PasetoSeed string // 32-byte hex Ed25519 seed
	CellID     int
	WorkerID   int
	// GoogleClientIDs seeds auth.google_client_ids when the DB value is empty.
	GoogleClientIDs string
	// EchoCodes returns verification codes in API responses and logs them.
	// It is an env flag, not a database setting, so it cannot be turned on in
	// production by editing app_settings.
	EchoCodes bool

	Media MediaConfig
}

// MediaConfig selects the object store and the processing pool.
//
// Storage is a process fact (where bytes go), so it is env, not app_settings.
// MEDIA_STORE=fs serves from a directory nginx exposes at MEDIA_PUBLIC_BASE;
// MEDIA_STORE=s3 works with MinIO, DigitalOcean Spaces, R2 or AWS.
type MediaConfig struct {
	Store      string // "fs" | "s3"
	FSRoot     string // fs: directory nginx serves at PublicBase
	PublicBase string // e.g. https://api.example.com/media or https://cdn.example.com
	S3Endpoint string
	S3Bucket   string
	S3Prefix   string // folder inside a shared bucket, e.g. "xani"
	S3Region   string
	S3Access   string
	S3Secret   string
	S3Path     bool // path-style addressing (MinIO)

	WorkDir       string
	Workers       int
	FFmpeg        string
	FFprobe       string
	FFmpegThreads int
	FFmpegPreset  string

	MaxVideoMB      int64
	MaxVideoSeconds int
	MaxImageMB      int64
}

// Load reads and validates configuration from the environment.
func Load() (Config, error) {
	cfg := Config{
		Addr:            getenv("IDENTITY_ADDR", ":8081"),
		DBURL:           os.Getenv("IDENTITY_DB_URL"),
		PasetoSeed:      os.Getenv("PASETO_SEED"),
		CellID:          getint("CELL_ID", 0),
		WorkerID:        getint("WORKER_ID", 0),
		GoogleClientIDs: os.Getenv("GOOGLE_CLIENT_IDS"),
		EchoCodes:       os.Getenv("AUTH_ECHO_CODES") == "1",
		Media: MediaConfig{
			Store:           getenv("MEDIA_STORE", "fs"),
			FSRoot:          getenv("MEDIA_FS_ROOT", "/var/lib/xani/media"),
			PublicBase:      strings.TrimRight(os.Getenv("MEDIA_PUBLIC_BASE"), "/"),
			S3Endpoint:      os.Getenv("MEDIA_S3_ENDPOINT"),
			S3Bucket:        os.Getenv("MEDIA_S3_BUCKET"),
			S3Prefix:        strings.Trim(os.Getenv("MEDIA_S3_PREFIX"), "/"),
			S3Region:        getenv("MEDIA_S3_REGION", "us-east-1"),
			S3Access:        os.Getenv("MEDIA_S3_ACCESS_KEY"),
			S3Secret:        os.Getenv("MEDIA_S3_SECRET_KEY"),
			S3Path:          os.Getenv("MEDIA_S3_PATH_STYLE") == "1",
			WorkDir:         getenv("MEDIA_WORK_DIR", "/var/lib/xani/media-work"),
			Workers:         getint("MEDIA_WORKERS", 1),
			FFmpeg:          getenv("MEDIA_FFMPEG", "ffmpeg"),
			FFprobe:         getenv("MEDIA_FFPROBE", "ffprobe"),
			FFmpegThreads:   getint("MEDIA_FFMPEG_THREADS", max(1, runtime.NumCPU()-1)),
			FFmpegPreset:    getenv("MEDIA_FFMPEG_PRESET", "veryfast"),
			MaxVideoMB:      int64(getint("MEDIA_MAX_VIDEO_MB", 2048)),
			MaxVideoSeconds: getint("MEDIA_MAX_VIDEO_SECONDS", 600),
			MaxImageMB:      int64(getint("MEDIA_MAX_IMAGE_MB", 25)),
		},
	}
	if cfg.DBURL == "" {
		return cfg, errors.New("IDENTITY_DB_URL is required")
	}
	if cfg.PasetoSeed == "" {
		return cfg, errors.New("PASETO_SEED is required (run: identity keygen)")
	}
	switch cfg.Media.Store {
	case "fs":
		if cfg.Media.PublicBase == "" {
			return cfg, errors.New("MEDIA_PUBLIC_BASE is required (the URL nginx serves MEDIA_FS_ROOT at)")
		}
	case "s3":
		if cfg.Media.S3Endpoint == "" || cfg.Media.S3Bucket == "" || cfg.Media.S3Access == "" || cfg.Media.S3Secret == "" {
			return cfg, errors.New("MEDIA_S3_ENDPOINT, MEDIA_S3_BUCKET, MEDIA_S3_ACCESS_KEY and MEDIA_S3_SECRET_KEY are required for MEDIA_STORE=s3")
		}
		if cfg.Media.PublicBase == "" {
			return cfg, errors.New("MEDIA_PUBLIC_BASE is required (bucket or CDN URL)")
		}
	default:
		return cfg, errors.New("MEDIA_STORE must be fs or s3")
	}
	return cfg, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getint(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

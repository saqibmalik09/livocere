// Package config bootstraps the identity service from environment variables.
// Env only bootstraps process-level facts (DB address, keys, cell identity).
// Product configuration (app name, device limits, provider client IDs) lives
// in app_settings and is dashboard-editable at runtime.
package config

import (
	"errors"
	"os"
	"strconv"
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
	}
	if cfg.DBURL == "" {
		return cfg, errors.New("IDENTITY_DB_URL is required")
	}
	if cfg.PasetoSeed == "" {
		return cfg, errors.New("PASETO_SEED is required (run: identity keygen)")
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

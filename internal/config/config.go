// Package config is what an operator can tell curiositycat, all of it in the environment.
package config

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"curiositycat/internal/proof"
)

const (
	// KeyEnv signs the challenges and the passes. Unset, one is made up at every start.
	KeyEnv = "CURIOSITYCAT_KEY"
	// DifficultyEnv is how many zero bits the hash of each nonce begins with. Each one more
	// doubles the work. A service can ask for another.
	DifficultyEnv = "CURIOSITYCAT_DIFFICULTY"
	// PassTTLEnv is how long a visitor who solved a challenge is not asked again.
	PassTTLEnv = "CURIOSITYCAT_PASS_TTL"
	// TrustedProxiesEnv is whose X-Forwarded-For is believed: addresses and ranges, "private"
	// or "none".
	TrustedProxiesEnv = "CURIOSITYCAT_TRUSTED_PROXIES"
	// LogLevelEnv is debug, info, warn or error.
	LogLevelEnv = "CURIOSITYCAT_LOG_LEVEL"
)

const (
	defaultDifficulty = 18
	defaultPassTTL    = 30 * 24 * time.Hour
	// minKey is what `openssl rand -hex 16` prints. A guessed key is a pass for anybody.
	minKey = 32
)

// Config is the environment, read and checked.
type Config struct {
	// Key is nil when none was given.
	Key            []byte
	Difficulty     int
	PassTTL        time.Duration
	TrustedProxies Proxies
	LogLevel       slog.Level
}

// Load reads the environment through getenv, and refuses what it cannot read rather than
// falling back to a default nobody asked for.
func Load(getenv func(string) string) (*Config, error) {
	get := func(k string) string { return strings.TrimSpace(getenv(k)) }
	cfg := &Config{Difficulty: defaultDifficulty, PassTTL: defaultPassTTL}

	if raw := get(KeyEnv); raw != "" {
		if len(raw) < minKey {
			return nil, fmt.Errorf("%s: %d characters is too short, at least %d are needed: openssl rand -hex 32", KeyEnv, len(raw), minKey)
		}
		cfg.Key = []byte(raw)
	}

	if raw := get(DifficultyEnv); raw != "" {
		n, err := proof.ParseDifficulty(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", DifficultyEnv, err)
		}
		cfg.Difficulty = n
	}

	if raw := get(PassTTLEnv); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Minute {
			return nil, fmt.Errorf("%s: %q is not a duration of a minute or more, as 720h", PassTTLEnv, raw)
		}
		cfg.PassTTL = d
	}

	var err error
	if cfg.TrustedProxies, err = ParseProxies(getenv(TrustedProxiesEnv)); err != nil {
		return nil, err
	}

	if raw := get(LogLevelEnv); raw != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(raw)); err != nil {
			return nil, fmt.Errorf("%s: %q is not debug, info, warn or error", LogLevelEnv, raw)
		}
	}
	return cfg, nil
}

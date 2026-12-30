package config

import (
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func TestDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Key != nil || cfg.Difficulty != 18 || cfg.PassTTL != 720*time.Hour || cfg.LogLevel != slog.LevelInfo {
		t.Errorf("defaults = %+v", cfg)
	}
	if !cfg.TrustedProxies.Trusts(netip.MustParseAddr("172.18.0.5")) {
		t.Error("a proxy on the Docker network is not trusted by default")
	}
}

func TestEverySettingIsRead(t *testing.T) {
	key := strings.Repeat("s", 32)
	cfg, err := Load(env(map[string]string{
		KeyEnv: key, DifficultyEnv: "12", PassTTLEnv: "24h", TrustedProxiesEnv: "none", LogLevelEnv: "debug",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if string(cfg.Key) != key || cfg.Difficulty != 12 || cfg.PassTTL != 24*time.Hour || cfg.LogLevel != slog.LevelDebug {
		t.Errorf("read %+v", cfg)
	}
	if cfg.TrustedProxies.Trusts(netip.MustParseAddr("172.18.0.5")) {
		t.Error("none trusts a private address")
	}
}

func TestWhatCannotBeReadIsRefused(t *testing.T) {
	for k, values := range map[string][]string{
		KeyEnv:            {"short"},
		DifficultyEnv:     {"0", "33", "-1", "hard"},
		PassTTLEnv:        {"30", "30d", "1s", "-1h"},
		TrustedProxiesEnv: {"proxy", "none,private", "10.0.0.0/99"},
		LogLevelEnv:       {"loud"},
	} {
		for _, v := range values {
			_, err := Load(env(map[string]string{k: v}))
			if err == nil {
				t.Errorf("%s=%s was accepted", k, v)
			} else if !strings.Contains(err.Error(), k) {
				t.Errorf("%s=%s: %v does not name the variable", k, v, err)
			}
		}
	}
}

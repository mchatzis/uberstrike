package config

import (
	"testing"
	"time"
)

func TestFromEnvDefaults(t *testing.T) {
	t.Setenv("ADDR", "")
	t.Setenv("ALLOWED_ORIGINS", "")
	t.Setenv("DEBUG_ENDPOINTS", "")
	t.Setenv("CLIENT_IDLE_TIMEOUT", "")

	cfg := FromEnv()
	if cfg.Addr != ":8080" {
		t.Fatalf("expected default addr, got %q", cfg.Addr)
	}
	if len(cfg.AllowedOrigins) == 0 {
		t.Fatal("expected default allowed origins")
	}
	if !cfg.DebugEnabled {
		t.Fatal("expected debug endpoints enabled by default")
	}
	if cfg.ClientIdle != 30*time.Second {
		t.Fatalf("expected default client idle timeout, got %s", cfg.ClientIdle)
	}
}

func TestFromEnvOverrides(t *testing.T) {
	t.Setenv("ADDR", ":9090")
	t.Setenv("ALLOWED_ORIGINS", "https://example.com, http://localhost:*")
	t.Setenv("DEBUG_ENDPOINTS", "false")
	t.Setenv("CLIENT_IDLE_TIMEOUT", "45s")

	cfg := FromEnv()
	if cfg.Addr != ":9090" {
		t.Fatalf("expected overridden addr, got %q", cfg.Addr)
	}
	if len(cfg.AllowedOrigins) != 2 || cfg.AllowedOrigins[0] != "https://example.com" {
		t.Fatalf("unexpected origins: %+v", cfg.AllowedOrigins)
	}
	if cfg.DebugEnabled {
		t.Fatal("expected debug endpoints disabled")
	}
	if cfg.ClientIdle != 45*time.Second {
		t.Fatalf("expected overridden client idle timeout, got %s", cfg.ClientIdle)
	}
}

func TestFromEnvRejectsInvalidIdleTimeout(t *testing.T) {
	t.Setenv("CLIENT_IDLE_TIMEOUT", "-1s")

	cfg := FromEnv()
	if cfg.ClientIdle != 30*time.Second {
		t.Fatalf("expected fallback client idle timeout, got %s", cfg.ClientIdle)
	}
}

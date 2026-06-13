package config

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	Addr           string
	AllowedOrigins []string
	DebugEnabled   bool
	ClientIdle     time.Duration
}

func FromEnv() Config {
	addr := strings.TrimSpace(os.Getenv("ADDR"))
	if addr == "" {
		addr = ":8080"
	}

	origins := splitCSV(os.Getenv("ALLOWED_ORIGINS"))
	if len(origins) == 0 {
		origins = []string{"http://localhost:*", "http://127.0.0.1:*", "http://[::1]:*"}
	}

	return Config{
		Addr:           addr,
		AllowedOrigins: origins,
		DebugEnabled:   boolEnv("DEBUG_ENDPOINTS", true),
		ClientIdle:     durationEnv("CLIENT_IDLE_TIMEOUT", 30*time.Second),
	}
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func boolEnv(key string, fallback bool) bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch value {
	case "":
		return fallback
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return fallback
	}
	return duration
}

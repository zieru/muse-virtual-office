package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	ServerHost      string
	ServerPort      string
	DatabaseURL     string
	APIKey          string
	WebPassword     string
	EnvFile         string
	GitHubRepo      string
	UseExternalHTML bool
	AppDebug        bool
	MaxAgentHops    int
	ChatHandoffMS   int
	GatewayURL      string
	GatewayModel    string
	GatewayAPIKey   string
	PublicDir       string
}

func Load() Config {
	envFile := strings.TrimSpace(os.Getenv("VOFFICE_ENV_FILE"))
	if envFile == "" {
		envFile = ".env"
	}
	loadDotEnv(envFile)

	return Config{
		ServerHost:      envOr("SERVER_HOST", "127.0.0.1"),
		ServerPort:      envOr("SERVER_PORT", "8080"),
		DatabaseURL:     envOr("DATABASE_URL", "sqlite://storage/app/database.sqlite?mode=rwc&journal_mode=wal&synchronous=normal&busy_timeout=5000"),
		APIKey:          envOr("VOFFICE_API_KEY", "voffice-secret-change-me"),
		WebPassword:     strings.TrimSpace(os.Getenv("VOFFICE_WEB_PASSWORD")),
		EnvFile:         envFile,
		GitHubRepo:      envOr("VOFFICE_GITHUB_REPO", "zieru/muse-virtual-office"),
		UseExternalHTML: envBool("VOFFICE_USE_EXTERNAL_HTML", false),
		AppDebug:        envBool("APP_DEBUG", false),
		MaxAgentHops:    envInt("VOFFICE_MAX_AGENT_HOPS", 10),
		ChatHandoffMS:   envInt("MUSE_CHAT_HANDOFF_MS", 2500),
		GatewayURL:      strings.TrimSpace(os.Getenv("MUSE_GATEWAY_URL")),
		GatewayModel:    envOr("MUSE_GATEWAY_MODEL", "default"),
		GatewayAPIKey:   strings.TrimSpace(os.Getenv("MUSE_GATEWAY_API_KEY")),
		PublicDir:       envOr("VOFFICE_PUBLIC_DIR", "public"),
	}
}

func (c Config) SQLitePath() string {
	raw := strings.TrimSpace(c.DatabaseURL)
	if raw == "" || raw == "sqlite::memory:" || raw == ":memory:" {
		return ":memory:"
	}
	raw = strings.TrimPrefix(raw, "sqlite://")
	raw = strings.TrimPrefix(raw, "sqlite:")
	if idx := strings.IndexByte(raw, '?'); idx >= 0 {
		raw = raw[:idx]
	}
	if raw == "" || raw == ":memory:" {
		return ":memory:"
	}
	return filepath.Clean(raw)
}

func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			if val[0] == '"' {
				val = strings.ReplaceAll(val[1:len(val)-1], `\"`, `"`)
				val = strings.ReplaceAll(val, `\\`, `\`)
			} else {
				val = val[1 : len(val)-1]
			}
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch v {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	default:
		return fallback
	}
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

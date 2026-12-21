package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is loaded from the environment (12-factor). Every knob has a safe
// default so a bare `gofreellmapi` binary runs with zero config.
type Config struct {
	Addr            string
	UpstreamTimeout time.Duration
	FirstByteBudget time.Duration
	RetryBudget     time.Duration
	AttemptBudget   time.Duration
	MaxIdleConns    int
	AgnesBaseURL    string
	AgnesAPIKey     string
	DBPath          string
	EncryptionKey   string
	AdminEmail      string
	AdminPassword   string
	StaticDir       string
	CacheEnabled    bool
	CacheTTL        time.Duration
	CacheMaxEntries int
}

func Load() Config {
	return Config{
		Addr:            getStr("ADDR", ":8080"),
		UpstreamTimeout: getDur("UPSTREAM_TIMEOUT_MS", 60*time.Second),
		FirstByteBudget: getDur("FIRST_BYTE_BUDGET_MS", 12*time.Second),
		RetryBudget:     getDur("RETRY_BUDGET_MS", 60*time.Second),
		AttemptBudget:   getDur("ATTEMPT_BUDGET_MS", 30*time.Second),
		MaxIdleConns:    getInt("MAX_IDLE_CONNS", 256),
		AgnesBaseURL:    getStr("AGNES_BASE_URL", "https://apihub.agnes-ai.com/v1"),
		AgnesAPIKey:     lookup("AGNES_API_KEY"),
		DBPath:          getStr("DB_PATH", "gofreellmapi.db"),
		EncryptionKey:   lookup("ENCRYPTION_KEY"),
		AdminEmail:      lookup("ADMIN_EMAIL"),
		AdminPassword:   lookup("ADMIN_PASSWORD"),
		StaticDir:       getStr("STATIC_DIR", "web/dist"),
		CacheEnabled:    getBool("CACHE_ENABLED", true),
		CacheTTL:        getDurSec("CACHE_TTL_SEC", 300),
		CacheMaxEntries: getInt("CACHE_MAX_ENTRIES", 5000),
	}
}

func getDurSec(k string, defSeconds int) time.Duration {
	if v := lookup(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Second
		}
	}
	return time.Duration(defSeconds) * time.Second
}

func getBool(k string, def bool) bool {
	if v := lookup(k); v != "" {
		return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
	}
	return def
}

// lookup reads GOFREELLMAPI_<key> first, falling back to the bare <key> so an
// existing deployment keeps working.
func lookup(key string) string {
	if v := os.Getenv("GOFREELLMAPI_" + key); v != "" {
		return v
	}
	return os.Getenv(key)
}

func getStr(k, def string) string {
	if v := lookup(k); v != "" {
		return v
	}
	return def
}

func getInt(k string, def int) int {
	if v := lookup(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getDur(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Millisecond
		}
	}
	return def
}

package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env            string
	Addr           string
	DatabaseURL    string
	JWTSecret      string
	JWTTTL         time.Duration
	CORSOrigins    []string
	PublicBaseURL  string
	UploadDir      string
	BrevoAPIKey    string
	BrevoFromEmail string
	BrevoFromName  string
	RequireVerify  bool
	AdminEmail     string
	AdminPassword  string
	Location       *time.Location
	Disciplines    []string
	MaxUploadMB    int64
	UploadQuotaMB  int64
	TrustedProxies []netip.Prefix
	MetricsToken   string
}

func Load() (*Config, error) {
	c := &Config{
		Env:            get("APP_ENV", "production"),
		Addr:           get("HTTP_ADDR", ":8080"),
		DatabaseURL:    get("DATABASE_URL", ""),
		JWTSecret:      get("JWT_SECRET", ""),
		JWTTTL:         time.Duration(getInt("JWT_TTL_HOURS", 24)) * time.Hour,
		CORSOrigins:    split(get("CORS_ORIGINS", "https://site.80.71.226.126.nip.io,https://phygitalcore.ru,https://www.phygitalcore.ru,http://localhost:5173,http://localhost:3000")),
		PublicBaseURL:  strings.TrimRight(get("PUBLIC_BASE_URL", ""), "/"),
		UploadDir:      get("UPLOAD_DIR", "/data/uploads"),
		BrevoAPIKey:    get("BREVO_API_KEY", ""),
		BrevoFromEmail: get("BREVO_SENDER_EMAIL", "no-reply@phygitalcore.ru"),
		BrevoFromName:  get("BREVO_SENDER_NAME", "PHYGITAL CORE"),
		RequireVerify:  getBool("REQUIRE_EMAIL_VERIFICATION", true),
		AdminEmail:     strings.ToLower(strings.TrimSpace(get("ADMIN_EMAIL", ""))),
		AdminPassword:  get("ADMIN_PASSWORD", ""),
		UploadQuotaMB:  int64(getInt("UPLOAD_QUOTA_MB", 10240)),
		MaxUploadMB:    int64(getInt("MAX_UPLOAD_MB", 10)),
		MetricsToken:   get("METRICS_TOKEN", ""),
		Disciplines:    split(get("DISCIPLINES", "Фиджитал-спорт,Киберспорт,Фиджитал-баскетбол,Фиджитал-футбол,Гонки,VR")),
	}
	loc, err := time.LoadLocation(get("APP_TIMEZONE", "Europe/Moscow"))
	if err != nil {
		return nil, fmt.Errorf("load timezone: %w", err)
	}
	c.Location = loc
	for _, cidr := range split(os.Getenv("TRUSTED_PROXY_CIDRS")) {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil || prefix.Bits() == 0 {
			return nil, fmt.Errorf("invalid TRUSTED_PROXY_CIDRS entry %q", cidr)
		}
		c.TrustedProxies = append(c.TrustedProxies, prefix)
	}
	if c.MaxUploadMB < 1 || c.MaxUploadMB > 1024 || c.UploadQuotaMB < c.MaxUploadMB || c.UploadQuotaMB > 1<<40 {
		return nil, fmt.Errorf("invalid upload size or quota")
	}
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}
	if c.AdminEmail != "" && c.AdminPassword != "" && len(c.AdminPassword) < 8 {
		return nil, fmt.Errorf("ADMIN_PASSWORD must be at least 8 characters")
	}
	return c, nil
}

func (c *Config) IsProd() bool { return c.Env == "production" }

func (c *Config) AllowedDiscipline(v string) bool {
	for _, d := range c.Disciplines {
		if strings.EqualFold(strings.TrimSpace(d), strings.TrimSpace(v)) {
			return true
		}
	}
	return false
}

func get(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func getInt(k string, def int) int {
	if v, ok := os.LookupEnv(k); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

func getBool(k string, def bool) bool {
	if v, ok := os.LookupEnv(k); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err == nil {
			return b
		}
	}
	return def
}

func split(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

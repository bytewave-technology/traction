package config

import (
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port                   string
	Mode                   string // "standalone" or "cloud"
	DBPath                 string
	ReplayDir              string
	SelfHosted             bool
	AppEnv                 string // "development" or "production"
	AppURL                 string
	ProxyTargetDomain      string
	RetentionDays          int
	BackupDir              string
	StripeSecretKey        string
	StripeWebhookSecret    string
	StripePriceProMonthly  string
	StripePriceProYearly   string
	StripePriceTeamMonthly string
	StripePriceTeamYearly  string
}

func Load() *Config {
	port := envOrDefault("PORT", "8080")
	mode := strings.ToLower(envOrDefault("MODE", "standalone"))
	dbPath := envOrDefault("DB_PATH", "./data/analytics.db")
	replayDir := envOrDefault("REPLAY_DIR", "./data/replays")
	selfHosted := envBool("SELF_HOSTED", true)
	appEnv := strings.ToLower(envOrDefault("APP_ENV", "development"))
	appURL := strings.TrimRight(envOrDefault("APP_URL", "http://localhost:"+port), "/")

	defaultProxyTarget := "proxy.usetraction.com.br"
	if u, err := url.Parse(appURL); err == nil && u.Hostname() != "" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		defaultProxyTarget = u.Hostname()
	}
	proxyTarget := strings.TrimSuffix(strings.ToLower(envOrDefault("PROXY_TARGET_DOMAIN", defaultProxyTarget)), ".")
	retentionDays, _ := strconv.Atoi(envOrDefault("RETENTION_DAYS", "180"))
	if retentionDays < 0 {
		retentionDays = 0
	}
	backupDir := strings.TrimSpace(os.Getenv("BACKUP_DIR"))

	return &Config{
		Port:                   port,
		Mode:                   mode,
		DBPath:                 dbPath,
		ReplayDir:              replayDir,
		SelfHosted:             selfHosted,
		AppEnv:                 appEnv,
		AppURL:                 appURL,
		ProxyTargetDomain:      proxyTarget,
		RetentionDays:          retentionDays,
		BackupDir:              backupDir,
		StripeSecretKey:        os.Getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret:    os.Getenv("STRIPE_WEBHOOK_SECRET"),
		StripePriceProMonthly:  os.Getenv("STRIPE_PRICE_PRO_MONTHLY"),
		StripePriceProYearly:   os.Getenv("STRIPE_PRICE_PRO_YEARLY"),
		StripePriceTeamMonthly: os.Getenv("STRIPE_PRICE_TEAM_MONTHLY"),
		StripePriceTeamYearly:  os.Getenv("STRIPE_PRICE_TEAM_YEARLY"),
	}
}

func (c *Config) IsProduction() bool {
	return c.AppEnv == "production"
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

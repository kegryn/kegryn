package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/internal/observability"
)

type Config struct {
	Observability       observability.Config
	Paddle              paddle.Config
	BillingCatalog      plans.CatalogConfig
	AppEnv              string   `env:"APP_ENV"                envDefault:"development"`
	FrontendURL         string   `env:"FRONTEND_URL"           envDefault:"http://localhost:3001"`
	AuthHMACKeys        string   `env:"AUTH_HMAC_KEYS"`
	BackendURL          string   `env:"BACKEND_URL"            envDefault:"http://localhost:8080"`
	Domain              string   `env:"DOMAIN"`
	DatabaseURL         string   `env:"DATABASE_URL"`
	ValkeyAddress       string   `env:"VALKEY_ADDRESS"         envDefault:"valkey:6379"`
	NATSURL             string   `env:"NATS_URL"`
	OpenSIPSMIURL       string   `env:"OPENSIPS_MI_URL"        envDefault:"http://opensips:8888/mi"`
	EncryptionKey       string   `env:"ENCRYPTION_KEY"`
	ReloopKey           string   `env:"RELOOP_KEY"`
	ReloopFrom          string   `env:"RELOOP_FROM"`
	TURNAuthSecret      string   `env:"TURN_AUTH_SECRET"`
	TURNAuthSecretFile  string   `env:"TURN_AUTH_SECRET_FILE"`
	TURNPublicURLs      []string `env:"TURN_PUBLIC_URLS"       envDefault:"stun:localhost:3478,turn:localhost:3478?transport=udp,turn:localhost:3478?transport=tcp" envSeparator:","`
	CORSOrigins         []string `env:"CORS_ORIGINS"           envDefault:"http://localhost:3000,http://127.0.0.1:3000"                                             envSeparator:","`
	TrustedProxyCIDRs   []string `env:"TRUSTED_PROXY_CIDRS"                                                                                                         envSeparator:","`
	SIPAllowedEgressIPs []string `env:"SIP_ALLOWED_EGRESS_IPS"                                                                                                      envSeparator:","`

	QdrantAddress              string `env:"QDRANT_ADDRESS"               envDefault:"qdrant:6334"`
	KnowledgeEmbeddingsAddress string `env:"KNOWLEDGE_EMBEDDINGS_ADDRESS"`
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}
	if path := strings.TrimSpace(cfg.TURNAuthSecretFile); path != "" {
		secret, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("read TURN_AUTH_SECRET_FILE: %w", err)
		}
		cfg.TURNAuthSecret = string(secret)
	}
	cfg.normalize()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) IsDevelopment() bool {
	return strings.EqualFold(c.AppEnv, "development")
}

func (c *Config) normalize() {
	c.AppEnv = strings.TrimSpace(c.AppEnv)
	c.Domain = strings.TrimSpace(c.Domain)
	c.FrontendURL = strings.TrimRight(strings.TrimSpace(c.FrontendURL), "/")
	c.AuthHMACKeys = strings.TrimSpace(c.AuthHMACKeys)
	c.BackendURL = strings.TrimRight(strings.TrimSpace(c.BackendURL), "/")
	c.DatabaseURL = strings.TrimSpace(c.DatabaseURL)
	c.ValkeyAddress = strings.TrimSpace(c.ValkeyAddress)
	c.NATSURL = strings.TrimSpace(c.NATSURL)
	c.KnowledgeEmbeddingsAddress = strings.TrimSpace(c.KnowledgeEmbeddingsAddress)
	c.OpenSIPSMIURL = strings.TrimRight(strings.TrimSpace(c.OpenSIPSMIURL), "/")
	c.EncryptionKey = strings.TrimSpace(c.EncryptionKey)
	c.TURNAuthSecret = strings.TrimSpace(c.TURNAuthSecret)
	c.TURNPublicURLs = normalizeStrings(c.TURNPublicURLs)
	c.CORSOrigins = normalizeStrings(c.CORSOrigins)
	c.TrustedProxyCIDRs = normalizeStrings(c.TrustedProxyCIDRs)
	c.SIPAllowedEgressIPs = normalizeStrings(c.SIPAllowedEgressIPs)
}

func normalizeStrings(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			result = append(result, value)
		}
	}
	return result
}

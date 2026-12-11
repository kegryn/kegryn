package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                string   `env:"APP_ENV" envDefault:"development"`
	FrontendURL           string   `env:"FRONTEND_URL" envDefault:"http://localhost:3000"`
	BFFIdentityPublicKeys string   `env:"BFF_IDENTITY_PUBLIC_KEYS"`
	BackendURL            string   `env:"BACKEND_URL" envDefault:"http://localhost:8080"`
	Domain                string   `env:"DOMAIN"`
	DatabaseURL           string   `env:"DATABASE_URL"`
	ValkeyAddress         string   `env:"VALKEY_ADDRESS" envDefault:"valkey:6379"`
	NATSURL               string   `env:"NATS_URL"`
	OpenSIPSMIURL         string   `env:"OPENSIPS_MI_URL" envDefault:"http://opensips:8888/mi"`
	EncryptionKey         string   `env:"ENCRYPTION_KEY"`
	TURNAuthSecret        string   `env:"TURN_AUTH_SECRET"`
	TURNAuthSecretFile    string   `env:"TURN_AUTH_SECRET_FILE"`
	TURNPublicURLs        []string `env:"TURN_PUBLIC_URLS" envSeparator:"," envDefault:"stun:localhost:3478,turn:localhost:3478?transport=udp,turn:localhost:3478?transport=tcp"`
	CORSOrigins           []string `env:"CORS_ORIGINS" envSeparator:"," envDefault:"http://localhost:3000,http://127.0.0.1:3000"`
	TrustedProxyCIDRs     []string `env:"TRUSTED_PROXY_CIDRS" envSeparator:","`
	SIPAllowedEgressIPs   []string `env:"SIP_ALLOWED_EGRESS_IPS" envSeparator:","`

	RuntimeGRPCAddress   string `env:"RUNTIME_GRPC_ADDRESS"`
	RuntimeTLSServerName string `env:"RUNTIME_TLS_SERVER_NAME"`
	RuntimeTLSCAFile     string `env:"RUNTIME_TLS_CA_FILE"`
	RuntimeTLSCertFile   string `env:"RUNTIME_TLS_CERT_FILE"`
	RuntimeTLSKeyFile    string `env:"RUNTIME_TLS_KEY_FILE"`

	BFFIdentityMLDSAPublicKeys string `env:"BFF_IDENTITY_ML_DSA_PUBLIC_KEYS"`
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
	c.BFFIdentityPublicKeys = strings.TrimSpace(c.BFFIdentityPublicKeys)
	c.BackendURL = strings.TrimRight(strings.TrimSpace(c.BackendURL), "/")
	c.DatabaseURL = strings.TrimSpace(c.DatabaseURL)
	c.ValkeyAddress = strings.TrimSpace(c.ValkeyAddress)
	c.NATSURL = strings.TrimSpace(c.NATSURL)
	c.OpenSIPSMIURL = strings.TrimRight(strings.TrimSpace(c.OpenSIPSMIURL), "/")
	c.RuntimeGRPCAddress = strings.TrimSpace(c.RuntimeGRPCAddress)
	c.RuntimeTLSServerName = strings.TrimSpace(c.RuntimeTLSServerName)
	c.RuntimeTLSCAFile = strings.TrimSpace(c.RuntimeTLSCAFile)
	c.RuntimeTLSCertFile = strings.TrimSpace(c.RuntimeTLSCertFile)
	c.RuntimeTLSKeyFile = strings.TrimSpace(c.RuntimeTLSKeyFile)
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

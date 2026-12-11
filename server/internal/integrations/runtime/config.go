package runtime

import (
	"fmt"
	"strings"
	"time"
)

type Config struct {
	Address        string
	ServerName     string
	CAFile         string
	CertFile       string
	KeyFile        string
	RequestTimeout time.Duration
}

func DefaultConfig(address string) Config {
	return Config{
		Address:        strings.TrimSpace(address),
		RequestTimeout: 5 * time.Second,
	}
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Address) == "" {
		return fmt.Errorf("runtime address is required")
	}
	if strings.TrimSpace(c.ServerName) == "" {
		return fmt.Errorf("runtime TLS server name is required")
	}
	if strings.TrimSpace(c.CAFile) == "" || strings.TrimSpace(c.CertFile) == "" || strings.TrimSpace(c.KeyFile) == "" {
		return fmt.Errorf("runtime CA, client certificate and key files are required")
	}
	if c.RequestTimeout <= 0 {
		return fmt.Errorf("runtime request timeout must be positive")
	}
	return nil
}

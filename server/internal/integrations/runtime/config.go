package runtime

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	ControlAddress = "172.30.7.2:8091"
	MediaHost      = "172.30.8.2"
	MediaAddress   = MediaHost + ":8091"
)

var tokenFormat = regexp.MustCompile("^[0-9a-f]{64}$")

func ValidToken(token string) bool {
	return tokenFormat.MatchString(token)
}

type Config struct {
	Address        string
	Token          string
	RequestTimeout time.Duration
}

func DefaultConfig(address, token string) Config {
	return Config{
		Address:        strings.TrimSpace(address),
		Token:          token,
		RequestTimeout: 5 * time.Second,
	}
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Address) == "" {
		return fmt.Errorf("runtime address is required")
	}
	if !ValidToken(c.Token) {
		return fmt.Errorf("service token must contain 64 lowercase hex characters")
	}
	if c.RequestTimeout <= 0 {
		return fmt.Errorf("runtime request timeout must be positive")
	}
	return nil
}

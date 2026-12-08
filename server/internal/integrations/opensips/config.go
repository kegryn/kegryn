package opensips

import (
	"strings"
	"time"
)

type Config struct {
	URL            string
	ConnectTimeout time.Duration
	RequestTimeout time.Duration
}

func DefaultConfig(url string) Config {
	return Config{
		URL:            strings.TrimSpace(url),
		ConnectTimeout: 5 * time.Second,
		RequestTimeout: 5 * time.Second,
	}
}

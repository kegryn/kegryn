package paddle

import (
	"fmt"
	"strings"
)

type Config struct {
	Environment   string `env:"PADDLE_ENVIRONMENT"`
	APIKey        string `env:"PADDLE_API_KEY"`
	WebhookSecret string `env:"PADDLE_WEBHOOK_SECRET"`
}

func (c Config) Validate() error {
	switch c.Environment {
	case "sandbox", "production":
	default:
		return fmt.Errorf("PADDLE_ENVIRONMENT must be sandbox or production")
	}
	if strings.TrimSpace(c.APIKey) == "" {
		return fmt.Errorf("PADDLE_API_KEY is required")
	}
	if strings.TrimSpace(c.WebhookSecret) == "" {
		return fmt.Errorf("PADDLE_WEBHOOK_SECRET is required")
	}
	return nil
}

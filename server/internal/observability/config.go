package observability

import (
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"strings"
)

type Config struct {
	LogLevel         string  `env:"LOG_LEVEL"                          envDefault:"info"`
	TraceEndpoint    string  `env:"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"`
	TraceSampleRatio float64 `env:"TRACE_SAMPLE_RATIO"                 envDefault:"0.1"`
}

func (c Config) validate() (slog.Level, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return 0, fmt.Errorf("invalid LOG_LEVEL")
	}
	if math.IsNaN(c.TraceSampleRatio) || c.TraceSampleRatio < 0 || c.TraceSampleRatio > 1 {
		return 0, fmt.Errorf("TRACE_SAMPLE_RATIO must be between 0 and 1")
	}
	if c.TraceEndpoint != "" {
		u, err := url.Parse(c.TraceEndpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
			u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
			return 0, fmt.Errorf("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT must be an HTTP or HTTPS gRPC origin")
		}
	}
	return level, nil
}

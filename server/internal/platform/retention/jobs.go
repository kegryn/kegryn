package retention

import "time"

type CleanupJobConfig struct {
	Interval  time.Duration
	BatchSize int32
}

func DefaultCleanupJobConfig() CleanupJobConfig {
	return CleanupJobConfig{Interval: time.Hour, BatchSize: 100}
}

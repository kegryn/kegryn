package pgconv

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// String converts sqlc/PostgreSQL values to their string representation.
func String(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""

	case string:
		return typed

	case []byte:
		return string(typed)

	default:
		return fmt.Sprint(typed)
	}
}

// TimestamptzToTime converts PostgreSQL timestamptz to time.Time.
// It returns the zero time if the value is invalid.
func TimestamptzToTime(value pgtype.Timestamptz) time.Time {
	if !value.Valid {
		return time.Time{}
	}

	return value.Time
}

// NullableTimestamptz converts a nullable time.Time to PostgreSQL
// timestamptz. A nil or zero time is treated as NULL.
func NullableTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil || value.IsZero() {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{
		Time:  value.UTC(),
		Valid: true,
	}
}

// TimeToTimestamptz converts a required time to a PostgreSQL timestamptz.
func TimeToTimestamptz(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}

// TimestamptzToTimePtr converts PostgreSQL timestamptz to *time.Time.
// It returns nil if the value is invalid.
func TimestamptzToTimePtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}

	t := value.Time

	return &t
}

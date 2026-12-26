package storage

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Credentials struct {
	AccessKeyID     string `json:"access_key_id"     writeOnly:"true"`
	SecretAccessKey string `json:"secret_access_key" writeOnly:"true"`
}

type CreateStorage struct {
	Credentials
	Name        string `json:"name"`
	EndpointURL string `json:"endpoint_url"`
	Bucket      string `json:"bucket"`
}

type Integration struct {
	ID          uuid.UUID `json:"id"             format:"uuid"`
	Name        string    `json:"name"`
	EndpointURL string    `json:"endpoint_url"`
	Bucket      string    `json:"bucket"`
	RecordCalls bool      `json:"record_calls"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func fromRow(row sqlc.StorageIntegration) Integration {
	return Integration{
		ID:          row.ID,
		Name:        row.Name,
		EndpointURL: row.EndpointUrl,
		Bucket:      row.Bucket,
		RecordCalls: row.RecordCalls,
		Status:      row.Status,
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
	}
}

type StorageList struct {
	Integrations []Integration `json:"storage_integrations" nullable:"false"`
}
type RecordingPolicy struct {
	RecordCalls *bool `json:"record_calls" nullable:"false"`
}

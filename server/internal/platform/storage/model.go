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
	Name         string `json:"name"`
	EndpointURL  string `json:"endpoint_url,omitempty"`
	Region       string `json:"region,omitempty"`
	Bucket       string `json:"bucket"`
	ObjectPrefix string `json:"object_prefix,omitempty"`
	RecordCalls  bool   `json:"record_calls,omitempty"`
	UsePathStyle bool   `json:"use_path_style,omitempty"`
}

type Integration struct {
	ID           uuid.UUID `json:"id"             format:"uuid"`
	Name         string    `json:"name"`
	EndpointURL  string    `json:"endpoint_url"`
	Region       string    `json:"region"`
	Bucket       string    `json:"bucket"`
	ObjectPrefix string    `json:"object_prefix"`
	RecordCalls  bool      `json:"record_calls"`
	UsePathStyle bool      `json:"use_path_style"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func fromRow(row sqlc.StorageIntegration) Integration {
	return Integration{
		ID:           row.ID,
		Name:         row.Name,
		EndpointURL:  row.EndpointUrl,
		Region:       row.Region,
		Bucket:       row.Bucket,
		ObjectPrefix: row.ObjectPrefix,
		RecordCalls:  row.RecordCalls,
		UsePathStyle: row.UsePathStyle,
		Status:       row.Status,
		CreatedAt:    row.CreatedAt.Time,
		UpdatedAt:    row.UpdatedAt.Time,
	}
}

type StorageList struct {
	Integrations []Integration `json:"storage_integrations" nullable:"false"`
}
type RecordingPolicy struct {
	RecordCalls *bool `json:"record_calls" nullable:"false"`
}

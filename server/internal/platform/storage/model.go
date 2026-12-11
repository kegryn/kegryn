package storage

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Credentials struct {
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
}

type CreateRequest struct {
	Credentials
	Name         string `json:"name"`
	EndpointURL  string `json:"endpoint_url"`
	Region       string `json:"region"`
	Bucket       string `json:"bucket"`
	ObjectPrefix string `json:"object_prefix"`
	UsePathStyle bool   `json:"use_path_style"`
}

type UpdateRequest struct {
	Name            *string `json:"name"`
	AccessKeyID     *string `json:"access_key_id"`
	SecretAccessKey *string `json:"secret_access_key"`
	Status          *string `json:"status"`
}

type Integration struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	EndpointURL  string    `json:"endpoint_url"`
	Region       string    `json:"region"`
	Bucket       string    `json:"bucket"`
	ObjectPrefix string    `json:"object_prefix"`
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
		UsePathStyle: row.UsePathStyle,
		Status:       row.Status,
		CreatedAt:    row.CreatedAt.Time,
		UpdatedAt:    row.UpdatedAt.Time,
	}
}

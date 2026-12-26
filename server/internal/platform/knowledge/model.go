package knowledge

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type CreateKnowledgeRequest struct {
	Name string `json:"name" minLength:"1" maxLength:"128"`
}

type KnowledgeCollection struct {
	ID             uuid.UUID `json:"id"              format:"uuid"`
	OrganizationID uuid.UUID `json:"organization_id" format:"uuid"`
	Name           string    `json:"name"`
	CreatedAt      time.Time `json:"created_at"`
}

func collection(row sqlc.KnowledgeCollection) KnowledgeCollection {
	return KnowledgeCollection{
		ID: row.ID, OrganizationID: row.OrganizationID,
		Name: row.Name, CreatedAt: row.CreatedAt.Time,
	}
}

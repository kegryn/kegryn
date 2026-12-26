package knowledge

import (
	"time"

	"github.com/google/uuid"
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

type SourceRevision struct {
	SourceID   uuid.UUID `json:"source_id"   format:"uuid"`
	RevisionID uuid.UUID `json:"revision_id" format:"uuid"`
	Name       string    `json:"name"`
	Status     string    `json:"status"                    enum:"pending_upload,uploaded,indexing,ready,failed"`
	CreatedAt  time.Time `json:"created_at"`
}

type pdfUpload struct {
	organizationID uuid.UUID
	knowledgeID    uuid.UUID
	sourceID       uuid.UUID
	revisionID     uuid.UUID
	storageID      uuid.UUID
	name           string
	objectKey      string
}

// LiveSession identifies a runtime assignment. The database supplies its agent and organization.
type LiveSession struct {
	ID         uuid.UUID
	InstanceID uuid.UUID
	Generation int64
}

type AgentAttachment struct {
	AgentID uuid.UUID `json:"agent_id" format:"uuid"`
	Name    string    `json:"name"`
}

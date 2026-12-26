package qdrant

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
	sdk "github.com/qdrant/go-client/qdrant"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	organizationField = "organization_id"
	knowledgeField    = "knowledge_id"
	sourceField       = "source_id"
	revisionField     = "revision_id"
	chunkField        = "chunk_index"
	textField         = "text"
)

type Revision struct {
	OrganizationID uuid.UUID
	KnowledgeID    uuid.UUID
	SourceID       uuid.UUID
	RevisionID     uuid.UUID
}

type Chunk struct {
	Index  int
	Text   string
	Vector []float32
}

type Result struct {
	KnowledgeID uuid.UUID
	SourceID    uuid.UUID
	RevisionID  uuid.UUID
	ChunkIndex  int
	Text        string
	Score       float32
}

func (r Revision) validate() error {
	if r.OrganizationID == uuid.Nil || r.KnowledgeID == uuid.Nil || r.SourceID == uuid.Nil ||
		r.RevisionID == uuid.Nil {
		return fmt.Errorf("Qdrant revision requires organization, knowledge, source, and revision IDs")
	}
	return nil
}

// Upsert writes a batch from one revision. Retrying the same chunk index replaces its point.
func (c *Client) Upsert(ctx context.Context, revision Revision, chunks []Chunk) error {
	if err := revision.validate(); err != nil {
		return err
	}
	if len(chunks) == 0 {
		return nil
	}

	points := make([]*sdk.PointStruct, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk.Index < 0 || strings.TrimSpace(chunk.Text) == "" {
			return fmt.Errorf("Qdrant chunk requires a nonnegative index and text")
		}
		if err := c.validateVector(chunk.Vector); err != nil {
			return err
		}
		id := uuid.NewSHA1(revision.RevisionID, []byte(strconv.Itoa(chunk.Index)))
		points = append(points, &sdk.PointStruct{
			Id:      sdk.NewIDUUID(id.String()),
			Vectors: sdk.NewVectors(chunk.Vector...),
			Payload: sdk.NewValueMap(map[string]any{
				organizationField: revision.OrganizationID.String(),
				knowledgeField:    revision.KnowledgeID.String(),
				sourceField:       revision.SourceID.String(),
				revisionField:     revision.RevisionID.String(),
				chunkField:        int64(chunk.Index),
				textField:         chunk.Text,
			}),
		})
	}
	result, err := c.sdk.Upsert(ctx, &sdk.UpsertPoints{
		CollectionName: c.collection,
		Wait:           sdk.PtrOf(true),
		Points:         points,
	})
	return completed("upsert Qdrant points", result, err)
}

func (c *Client) DeleteRevision(ctx context.Context, revision Revision) error {
	if err := revision.validate(); err != nil {
		return err
	}
	result, err := c.sdk.Delete(ctx, &sdk.DeletePoints{
		CollectionName: c.collection,
		Wait:           sdk.PtrOf(true),
		Points: sdk.NewPointsSelectorFilter(&sdk.Filter{Must: []*sdk.Condition{
			sdk.NewMatch(organizationField, revision.OrganizationID.String()),
			sdk.NewMatch(knowledgeField, revision.KnowledgeID.String()),
			sdk.NewMatch(sourceField, revision.SourceID.String()),
			sdk.NewMatch(revisionField, revision.RevisionID.String()),
		}}),
	})
	if status.Code(err) == codes.NotFound {
		return nil
	}
	return completed("delete Qdrant revision", result, err)
}

// Search expects revision IDs resolved from the agent's authorized attachments by the caller.
func (c *Client) Search(
	ctx context.Context,
	organizationID uuid.UUID,
	revisionIDs []uuid.UUID,
	vector []float32,
	limit uint64,
) ([]Result, error) {
	if organizationID == uuid.Nil || limit == 0 {
		return nil, fmt.Errorf("Qdrant search requires an organization ID and a positive limit")
	}
	if len(revisionIDs) == 0 {
		return []Result{}, nil
	}
	if err := c.validateVector(vector); err != nil {
		return nil, err
	}

	revisions := make([]string, 0, len(revisionIDs))
	for _, id := range revisionIDs {
		if id == uuid.Nil {
			return nil, fmt.Errorf("Qdrant search revision IDs must be nonzero")
		}
		revisions = append(revisions, id.String())
	}
	points, err := c.sdk.Query(ctx, &sdk.QueryPoints{
		CollectionName: c.collection,
		Query:          sdk.NewQuery(vector...),
		Limit:          sdk.PtrOf(limit),
		Filter: &sdk.Filter{Must: []*sdk.Condition{
			sdk.NewMatch(organizationField, organizationID.String()),
			sdk.NewMatchKeywords(revisionField, revisions...),
		}},
		WithPayload: sdk.NewWithPayloadInclude(
			knowledgeField,
			sourceField,
			revisionField,
			chunkField,
			textField,
		),
	})
	if err != nil {
		return nil, fmt.Errorf("search Qdrant: %w", err)
	}

	results := make([]Result, 0, len(points))
	for _, point := range points {
		payload := point.GetPayload()
		knowledgeID, knowledgeErr := uuid.Parse(payload[knowledgeField].GetStringValue())
		sourceID, sourceErr := uuid.Parse(payload[sourceField].GetStringValue())
		revisionID, revisionErr := uuid.Parse(payload[revisionField].GetStringValue())
		if knowledgeErr != nil || sourceErr != nil || revisionErr != nil {
			return nil, fmt.Errorf("Qdrant point contains invalid source metadata")
		}
		results = append(results, Result{
			KnowledgeID: knowledgeID,
			SourceID:    sourceID,
			RevisionID:  revisionID,
			ChunkIndex:  int(payload[chunkField].GetIntegerValue()),
			Text:        payload[textField].GetStringValue(),
			Score:       point.GetScore(),
		})
	}
	return results, nil
}

func (c *Client) validateVector(vector []float32) error {
	if uint64(len(vector)) != c.dimensions {
		return fmt.Errorf("Qdrant vector must have %d dimensions", c.dimensions)
	}
	for _, value := range vector {
		if number := float64(value); math.IsNaN(number) || math.IsInf(number, 0) {
			return fmt.Errorf("Qdrant vector values must be finite")
		}
	}
	return nil
}

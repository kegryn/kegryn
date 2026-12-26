package knowledge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/embeddings"
	"github.com/kegryn/kegryn/server/internal/integrations/qdrant"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
)

const (
	maxPDFTextBytes = 2 << 20
	maxPDFChunks    = 512
	chunkRunes      = 1400
	overlapRunes    = 180
)

var errPDFText = errors.New("PDF has no usable text or exceeds the indexing limits")

type IndexJob struct {
	repo    *Repository
	storage *storage.Service
	index   *Index
}

func NewIndexJob(repo *Repository, storage *storage.Service, index *Index) *IndexJob {
	return &IndexJob{repo: repo, storage: storage, index: index}
}

func (j *IndexJob) run(ctx context.Context, revisionID uuid.UUID, lastAttempt bool) (bool, error) {
	attemptID := uuid.New()
	row, err := j.repo.claimIndex(ctx, revisionID, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		state, err := j.repo.indexStatus(ctx, revisionID)
		return errors.Is(err, pgx.ErrNoRows) || (err == nil && (state == "ready" || state == "failed")), err
	}
	if err != nil {
		return false, err
	}

	indexErr := j.indexPDF(ctx, revisionID, row)
	status := "ready"
	if indexErr != nil {
		status = "uploaded"
		if errors.Is(indexErr, errPDFText) || (lastAttempt && !errors.Is(ctx.Err(), context.Canceled)) {
			status = "failed"
		}
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := j.repo.finishIndex(finishCtx, revisionID, attemptID, status); err != nil {
		return false, errors.Join(indexErr, err)
	}
	return status != "uploaded", indexErr
}

func (j *IndexJob) indexPDF(
	ctx context.Context,
	revisionID uuid.UUID,
	row sqlc.ClaimKnowledgeIndexRow,
) error {
	object, err := j.storage.KnowledgeObject(ctx, row.OrganizationID, row.StorageIntegrationID, row.ObjectKey)
	if err != nil {
		return err
	}
	defer object.Body.Close()
	pdf, err := io.ReadAll(io.LimitReader(object.Body, maxPDFSize+1))
	if err != nil {
		return fmt.Errorf("read knowledge PDF: %w", err)
	}
	if len(pdf) > maxPDFSize || validatePDF(pdf) != nil {
		return errPDFText
	}
	extractCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	text, err := extractPDF(extractCtx, pdf)
	if err != nil {
		return err
	}
	chunks := chunkText(text)
	if len(chunks) == 0 || len(chunks) > maxPDFChunks {
		return errPDFText
	}

	if err := j.index.vectors.EnsureCollection(ctx); err != nil {
		return err
	}
	revision := qdrant.Revision{
		OrganizationID: row.OrganizationID, KnowledgeID: row.KnowledgeID,
		SourceID: row.SourceID, RevisionID: revisionID,
	}
	// A retry can replace a partially indexed revision, including chunks beyond the current end.
	if err := j.index.vectors.DeleteRevision(ctx, revision); err != nil {
		return err
	}
	for offset := 0; offset < len(chunks); offset += embeddings.BatchSize {
		batch := chunks[offset:min(offset+embeddings.BatchSize, len(chunks))]
		vectors, err := j.index.embeddings.Documents(ctx, batch)
		if err != nil {
			return err
		}
		points := make([]qdrant.Chunk, len(batch))
		for i, text := range batch {
			points[i] = qdrant.Chunk{Index: offset + i, Text: text, Vector: vectors[i]}
		}
		if err := j.index.vectors.Upsert(ctx, revision, points); err != nil {
			return err
		}
	}
	return nil
}

type limitedText struct {
	buffer bytes.Buffer
}

func (text *limitedText) Write(data []byte) (int, error) {
	if text.buffer.Len()+len(data) > maxPDFTextBytes {
		return 0, errPDFText
	}
	return text.buffer.Write(data)
}

func extractPDF(ctx context.Context, pdf []byte) (string, error) {
	cmd := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-nopgbrk", "-", "-")
	cmd.Stdin = bytes.NewReader(pdf)
	text := new(limitedText)
	cmd.Stdout = text
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, exec.ErrNotFound) {
			return "", err
		}
		return "", errPDFText
	}
	return text.buffer.String(), nil
}

func chunkText(text string) []string {
	normalized := []rune(strings.Join(strings.Fields(text), " "))
	var chunks []string
	for start := 0; start < len(normalized); {
		end := min(start+chunkRunes, len(normalized))
		if end < len(normalized) {
			for candidate := end; candidate > end-overlapRunes; candidate-- {
				if unicode.IsSpace(normalized[candidate]) {
					end = candidate
					break
				}
			}
		}
		chunks = append(chunks, strings.TrimSpace(string(normalized[start:end])))
		if end == len(normalized) || len(chunks) > maxPDFChunks {
			break
		}
		start = end - overlapRunes
		for start < end && !unicode.IsSpace(normalized[start]) {
			start++
		}
	}
	return chunks
}

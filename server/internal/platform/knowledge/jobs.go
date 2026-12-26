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

// CleanupJob polls durable deletion records independently of the indexing consumer.
type CleanupJob struct {
	repo    *Repository
	storage *storage.Service
	vectors *qdrant.Client
}

func NewCleanupJob(repo *Repository, storage *storage.Service, address string) (*CleanupJob, error) {
	vectors, err := openVectors(address)
	if err != nil {
		return nil, err
	}
	return &CleanupJob{repo: repo, storage: storage, vectors: vectors}, nil
}

func (j *CleanupJob) Close() error {
	return j.vectors.Close()
}

func (j *CleanupJob) Run(ctx context.Context, report func(error)) error {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		found, err := j.cleanupNext(ctx)
		if err != nil && ctx.Err() == nil {
			report(err)
		}
		if found && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return ctx.Err()
}

func (j *CleanupJob) cleanupNext(ctx context.Context) (bool, error) {
	// Finish before the database lease expires so another worker can safely retry.
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := j.repo.abandonStaleUploads(ctx); err != nil {
		return false, fmt.Errorf("reconcile stale knowledge uploads: %w", err)
	}
	source, err := j.repo.claimCleanup(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	revisions, err := j.repo.cleanupRevisions(ctx, source)
	if err != nil {
		return true, err
	}
	for _, revision := range revisions {
		key := qdrant.Revision{
			OrganizationID: source.OrganizationID, KnowledgeID: source.KnowledgeID,
			SourceID: source.ID, RevisionID: revision.ID,
		}
		if err := j.vectors.DeleteRevision(ctx, key); err != nil {
			return true, fmt.Errorf("clean knowledge vectors for revision %s: %w", revision.ID, err)
		}
		if err := j.storage.DeleteKnowledgeObject(
			ctx, source.OrganizationID, revision.StorageIntegrationID, revision.ObjectKey,
		); err != nil {
			return true, fmt.Errorf("clean knowledge PDF for revision %s: %w", revision.ID, err)
		}
		if err := j.repo.finishCleanupRevision(ctx, source, revision.ID); err != nil {
			return true, err
		}
	}
	return true, j.repo.finishCleanup(ctx, source)
}

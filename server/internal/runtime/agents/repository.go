package agents

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Database interface {
	Begin(context.Context) (pgx.Tx, error)
}

type Repository struct {
	db      Database
	queries *sqlc.Queries
	cipher  *encryption.Cipher
}

func NewRepository(db Database, queries *sqlc.Queries, cipher *encryption.Cipher) *Repository {
	return &Repository{db: db, queries: queries, cipher: cipher}
}

func (r *Repository) GetVersion(ctx context.Context, org, id uuid.UUID) (sqlc.AgentVersion, error) {
	return r.queries.GetAgentVersion(ctx, sqlc.GetAgentVersionParams{OrganizationID: org, ID: id})
}

func credentialScope(org, id uuid.UUID, provider string) string {
	return "runtime/" + org.String() + "/" + provider + "/" + id.String()
}

// Resolve only managed references. Older published versions use mounted worker secrets.
func (r *Repository) Resolve(ctx context.Context, org uuid.UUID, ref ModelReference) (string, error) {
	raw, managed := strings.CutPrefix(ref.CredentialRef, "managed:")
	if !managed {
		return "", nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return "", apperror.NewBadRequest("invalid credential reference")
	}
	encrypted, err := r.queries.GetRuntimeCredential(
		ctx,
		sqlc.GetRuntimeCredentialParams{OrganizationID: org, ID: id, Provider: ref.Provider},
	)
	if err != nil {
		return "", err
	}
	return r.cipher.DecryptForScope(credentialScope(org, id, ref.Provider), encrypted)
}

// Take a per-agent lock before the MAX(version) query takes its snapshot.
func (r *Repository) publish(
	ctx context.Context,
	params sqlc.CreateAgentVersionParams,
) (sqlc.AgentVersion, error) {
	var version sqlc.AgentVersion
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return version, err
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	_, err = q.LockAgentForPublish(
		ctx,
		sqlc.LockAgentForPublishParams{OrganizationID: params.OrganizationID, ID: params.AgentID},
	)
	if err != nil {
		return version, err
	}
	version, err = q.CreateAgentVersion(ctx, params)
	if err != nil {
		return version, err
	}
	return version, tx.Commit(ctx)
}

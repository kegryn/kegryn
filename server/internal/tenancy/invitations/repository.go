package invitations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

type Repository struct {
	pool      *pgxpool.Pool
	publisher Publisher
}

func NewRepository(pool *pgxpool.Pool, publisher Publisher) *Repository {
	if pool == nil {
		return nil
	}

	return &Repository{
		pool:      pool,
		publisher: publisher,
	}
}

func (r *Repository) Create(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	input CreateInput,
	token string,
) (Invitation, error) {
	if r == nil || r.pool == nil {
		return Invitation{}, ErrUnavailable
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Invitation{}, fmt.Errorf("invitation: begin create: %w", err)
	}
	defer tx.Rollback(ctx)

	actor, err := resolveActor(ctx, tx, principal, tenantID)
	if err != nil {
		return Invitation{}, err
	}
	if actor.Role != RoleAdmin && actor.Role != RoleOwner {
		return Invitation{}, ErrForbidden
	}
	if actor.Role == RoleAdmin && input.Role != RoleMember {
		return Invitation{}, ErrForbidden
	}
	var alreadyMember bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM tenant_members AS tm
			INNER JOIN users AS u ON u.id = tm.user_id
			WHERE tm.tenant_id = $1 AND u.email = $2
		)
	`, tenantID, input.Email).Scan(&alreadyMember)
	if err != nil {
		return Invitation{}, fmt.Errorf("invitation: check existing membership: %w", err)
	}
	if alreadyMember {
		return Invitation{}, ErrAlreadyMember
	}

	if _, err := tx.Exec(ctx, `
		UPDATE tenant_invitations
		SET status = 'expired', updated_at = NOW()
		WHERE tenant_id = $1
		  AND email = $2
		  AND status = 'pending'
		  AND expires_at <= NOW()
	`, tenantID, input.Email); err != nil {
		return Invitation{}, fmt.Errorf("invitation: expire previous invitation: %w", err)
	}

	var row invitationRow
	err = tx.QueryRow(ctx, `
		INSERT INTO tenant_invitations (
			tenant_id, invited_by, email, role, token_hash, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, NOW() + ($6 * INTERVAL '1 microsecond'))
		RETURNING id, tenant_id, invited_by, email, role, status,
		          expires_at, accepted_at, created_at, updated_at
	`, tenantID, actor.UserID, input.Email, string(input.Role), hashToken(token), invitationLifetime.Microseconds()).Scan(
		&row.ID, &row.TenantID, &row.InvitedBy, &row.Email, &row.Role, &row.Status,
		&row.ExpiresAt, &row.AcceptedAt, &row.CreatedAt, &row.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return Invitation{}, ErrAlreadyPending
		}
		return Invitation{}, fmt.Errorf("invitation: create: %w", err)
	}

	invitation := mapInvitation(row)
	if r.publisher != nil {
		if err := r.publisher.PublishInvitationCreated(ctx, tx, invitation, token); err != nil {
			return Invitation{}, fmt.Errorf("invitation: publish created event: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Invitation{}, fmt.Errorf("invitation: commit create: %w", err)
	}

	return invitation, nil
}

func (r *Repository) List(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
) ([]Invitation, error) {
	if r == nil || r.pool == nil {
		return nil, ErrUnavailable
	}

	var actorRole string
	err := r.pool.QueryRow(ctx, `
		SELECT actor.role
		FROM tenant_members AS actor
		INNER JOIN users AS u ON u.id = actor.user_id
		INNER JOIN tenants AS t ON t.id = actor.tenant_id
		WHERE actor.tenant_id = $1
		  AND u.identity_issuer = $2
		  AND u.identity_subject = $3
		  AND t.status = 'active'
	`, tenantID, principal.Issuer, principal.Subject).Scan(&actorRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("invitation: authorize list: %w", err)
	}
	if actorRole != "owner" && actorRole != "admin" {
		return nil, ErrForbidden
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, tenant_id, invited_by, email, role, status,
		       expires_at, accepted_at, created_at, updated_at
		FROM tenant_invitations
		WHERE tenant_id = $1
		ORDER BY created_at DESC
	`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("invitation: list: %w", err)
	}
	defer rows.Close()

	items := make([]Invitation, 0)
	for rows.Next() {
		var row invitationRow
		if err := rows.Scan(
			&row.ID, &row.TenantID, &row.InvitedBy, &row.Email, &row.Role, &row.Status,
			&row.ExpiresAt, &row.AcceptedAt, &row.CreatedAt, &row.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("invitation: scan list: %w", err)
		}
		items = append(items, mapInvitation(row))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("invitation: iterate list: %w", err)
	}

	return items, nil
}

func (r *Repository) Revoke(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	invitationID uuid.UUID,
) error {
	if r == nil || r.pool == nil {
		return ErrUnavailable
	}

	tag, err := r.pool.Exec(ctx, `
		UPDATE tenant_invitations AS i
		SET status = 'revoked', updated_at = NOW()
		FROM tenant_members AS actor
		INNER JOIN users AS u ON u.id = actor.user_id
		INNER JOIN tenants AS t ON t.id = actor.tenant_id
		WHERE i.id = $1
		  AND i.tenant_id = $2
		  AND i.status = 'pending'
		  AND actor.tenant_id = i.tenant_id
		  AND u.identity_issuer = $3
		  AND u.identity_subject = $4
		  AND t.status = 'active'
		  AND (
		      actor.role = 'owner'
		      OR (actor.role = 'admin' AND i.role = 'member')
		  )
	`, invitationID, tenantID, principal.Issuer, principal.Subject)
	if err != nil {
		return fmt.Errorf("invitation: revoke: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *Repository) Accept(
	ctx context.Context,
	principal auth.Principal,
	input AcceptInput,
) (Invitation, error) {
	if r == nil || r.pool == nil {
		return Invitation{}, ErrUnavailable
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Invitation{}, fmt.Errorf("invitation: begin accept: %w", err)
	}
	defer tx.Rollback(ctx)

	var row invitationRow
	err = tx.QueryRow(ctx, `
		SELECT id, tenant_id, invited_by, email, role, status,
		       expires_at, accepted_at, created_at, updated_at
		FROM tenant_invitations
		WHERE token_hash = $1
		FOR UPDATE
	`, hashToken(input.Token)).Scan(
		&row.ID, &row.TenantID, &row.InvitedBy, &row.Email, &row.Role, &row.Status,
		&row.ExpiresAt, &row.AcceptedAt, &row.CreatedAt, &row.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, ErrNotFound
	}
	if err != nil {
		return Invitation{}, fmt.Errorf("invitation: find for accept: %w", err)
	}
	if row.Status != "pending" {
		return Invitation{}, ErrNotPending
	}
	if !row.ExpiresAt.After(time.Now()) {
		_, err := tx.Exec(ctx, `
			UPDATE tenant_invitations
			SET status = 'expired', updated_at = NOW()
			WHERE id = $1 AND status = 'pending'
		`, row.ID)
		if err != nil {
			return Invitation{}, fmt.Errorf("invitation: mark expired: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return Invitation{}, fmt.Errorf("invitation: commit expiry: %w", err)
		}
		return Invitation{}, ErrExpired
	}

	var userID uuid.UUID
	var email string
	err = tx.QueryRow(ctx, `
		SELECT id, email
		FROM users
		WHERE identity_issuer = $1 AND identity_subject = $2
	`, principal.Issuer, principal.Subject).Scan(&userID, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, ErrNotFound
	}
	if err != nil {
		return Invitation{}, fmt.Errorf("invitation: resolve accepting user: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(email), strings.TrimSpace(row.Email)) {
		return Invitation{}, ErrEmailMismatch
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO tenant_members (tenant_id, user_id, role)
		SELECT $1, $2, $3
		WHERE EXISTS (
			SELECT 1 FROM tenants WHERE id = $1 AND status = 'active'
		)
		ON CONFLICT (tenant_id, user_id) DO NOTHING
	`, row.TenantID, userID, row.Role)
	if err != nil {
		return Invitation{}, fmt.Errorf("invitation: create membership: %w", err)
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM tenant_members WHERE tenant_id = $1 AND user_id = $2)
		`, row.TenantID, userID).Scan(&exists); err != nil {
			return Invitation{}, fmt.Errorf("invitation: verify membership: %w", err)
		}
		if exists {
			return Invitation{}, ErrAlreadyMember
		}
		return Invitation{}, ErrNotFound
	}

	err = tx.QueryRow(ctx, `
		UPDATE tenant_invitations
		SET status = 'accepted', accepted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'pending' AND expires_at > NOW()
		RETURNING id, tenant_id, invited_by, email, role, status,
		          expires_at, accepted_at, created_at, updated_at
	`, row.ID).Scan(
		&row.ID, &row.TenantID, &row.InvitedBy, &row.Email, &row.Role, &row.Status,
		&row.ExpiresAt, &row.AcceptedAt, &row.CreatedAt, &row.UpdatedAt,
	)
	if err != nil {
		return Invitation{}, fmt.Errorf("invitation: mark accepted: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Invitation{}, fmt.Errorf("invitation: commit accept: %w", err)
	}

	return mapInvitation(row), nil
}

func (r *Repository) Expire(ctx context.Context, limit int) (int64, error) {
	if r == nil || r.pool == nil {
		return 0, ErrUnavailable
	}
	if limit <= 0 {
		limit = 100
	}

	tag, err := r.pool.Exec(ctx, `
		UPDATE tenant_invitations
		SET status = 'expired', updated_at = NOW()
		WHERE id IN (
			SELECT id
			FROM tenant_invitations
			WHERE status = 'pending' AND expires_at <= NOW()
			ORDER BY expires_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
	`, limit)
	if err != nil {
		return 0, fmt.Errorf("invitation: expire: %w", err)
	}

	return tag.RowsAffected(), nil
}

type invitationRow struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	InvitedBy  uuid.UUID
	Email      string
	Role       string
	Status     string
	ExpiresAt  time.Time
	AcceptedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func resolveActor(
	ctx context.Context,
	tx pgx.Tx,
	principal auth.Principal,
	tenantID uuid.UUID,
) (Actor, error) {
	var actor Actor
	err := tx.QueryRow(ctx, `
		SELECT u.id, u.email, tm.role
		FROM tenant_members AS tm
		INNER JOIN users AS u ON u.id = tm.user_id
		INNER JOIN tenants AS t ON t.id = tm.tenant_id
		WHERE tm.tenant_id = $1
		  AND u.identity_issuer = $2
		  AND u.identity_subject = $3
		  AND t.status = 'active'
		FOR UPDATE OF tm
	`, tenantID, principal.Issuer, principal.Subject).Scan(
		&actor.UserID, &actor.Email, &actor.Role,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Actor{}, ErrNotFound
	}
	if err != nil {
		return Actor{}, fmt.Errorf("invitation: resolve actor: %w", err)
	}

	return actor, nil
}

func mapInvitation(row invitationRow) Invitation {
	return Invitation{
		ID:         row.ID,
		TenantID:   row.TenantID,
		InvitedBy:  row.InvitedBy,
		Email:      row.Email,
		Role:       Role(row.Role),
		Status:     Status(row.Status),
		ExpiresAt:  row.ExpiresAt,
		AcceptedAt: row.AcceptedAt,
		CreatedAt:  row.CreatedAt,
		UpdatedAt:  row.UpdatedAt,
	}
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

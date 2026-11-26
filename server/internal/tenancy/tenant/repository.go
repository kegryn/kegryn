package tenant

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	if pool == nil {
		return nil
	}
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, principal auth.Principal, input CreateInput) (Tenant, error) {
	if r == nil || r.pool == nil {
		return Tenant{}, ErrUnavailable
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Tenant{}, fmt.Errorf("tenant: begin create: %w", err)
	}
	defer tx.Rollback(ctx)

	var userID uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT id FROM users WHERE identity_issuer = $1 AND identity_subject = $2`,
		principal.Issuer, principal.Subject,
	).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, ErrUserNotProvisioned
	}
	if err != nil {
		return Tenant{}, fmt.Errorf("tenant: resolve owner: %w", err)
	}

	var tenant Tenant
	err = tx.QueryRow(ctx, `
		INSERT INTO tenants (name, email, status)
		VALUES ($1, $2, 'active')
		RETURNING id, name, email, status, customer_id, created_at, updated_at
	`, input.Name, input.Email).Scan(
		&tenant.ID, &tenant.Name, &tenant.Email, &tenant.Status,
		&tenant.CustomerID, &tenant.CreatedAt, &tenant.UpdatedAt,
	)
	if err != nil {
		return Tenant{}, fmt.Errorf("tenant: insert tenant: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO tenant_members (tenant_id, user_id, role)
		VALUES ($1, $2, 'owner')
	`, tenant.ID, userID)
	if err != nil {
		return Tenant{}, fmt.Errorf("tenant: add initial owner: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Tenant{}, fmt.Errorf("tenant: commit create: %w", err)
	}
	return tenant, nil
}

func (r *Repository) List(ctx context.Context, principal auth.Principal) ([]Tenant, error) {
	if r == nil || r.pool == nil {
		return nil, ErrUnavailable
	}
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.name, t.email, t.status, t.customer_id, t.created_at, t.updated_at
		FROM tenants AS t
		INNER JOIN tenant_members AS tm ON tm.tenant_id = t.id
		INNER JOIN users AS u ON u.id = tm.user_id
		WHERE u.identity_issuer = $1
		  AND u.identity_subject = $2
		  AND t.status = 'active'
		ORDER BY t.created_at DESC
	`, principal.Issuer, principal.Subject)
	if err != nil {
		return nil, fmt.Errorf("tenant: list: %w", err)
	}
	defer rows.Close()

	tenants := make([]Tenant, 0)
	for rows.Next() {
		var tenant Tenant
		if err := rows.Scan(
			&tenant.ID, &tenant.Name, &tenant.Email, &tenant.Status,
			&tenant.CustomerID, &tenant.CreatedAt, &tenant.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("tenant: scan list: %w", err)
		}
		tenants = append(tenants, tenant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tenant: iterate list: %w", err)
	}
	return tenants, nil
}

func (r *Repository) Get(ctx context.Context, principal auth.Principal, id uuid.UUID) (Tenant, error) {
	if r == nil || r.pool == nil {
		return Tenant{}, ErrUnavailable
	}
	var tenant Tenant
	err := r.pool.QueryRow(ctx, `
		SELECT t.id, t.name, t.email, t.status, t.customer_id, t.created_at, t.updated_at
		FROM tenants AS t
		INNER JOIN tenant_members AS tm ON tm.tenant_id = t.id
		INNER JOIN users AS u ON u.id = tm.user_id
		WHERE t.id = $1
		  AND u.identity_issuer = $2
		  AND u.identity_subject = $3
		  AND t.status = 'active'
		LIMIT 1
	`, id, principal.Issuer, principal.Subject).Scan(
		&tenant.ID, &tenant.Name, &tenant.Email, &tenant.Status,
		&tenant.CustomerID, &tenant.CreatedAt, &tenant.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, ErrNotFound
	}
	if err != nil {
		return Tenant{}, fmt.Errorf("tenant: get: %w", err)
	}
	return tenant, nil
}

func (r *Repository) Update(ctx context.Context, principal auth.Principal, id uuid.UUID, input UpdateInput) (Tenant, error) {
	if r == nil || r.pool == nil {
		return Tenant{}, ErrUnavailable
	}
	var tenant Tenant
	err := r.pool.QueryRow(ctx, `
		UPDATE tenants AS t
		SET name = COALESCE($1, t.name),
		    email = COALESCE($2, t.email),
		    updated_at = NOW()
		WHERE t.id = $3
		  AND t.status = 'active'
		  AND EXISTS (
			SELECT 1
			FROM tenant_members AS tm
			INNER JOIN users AS u ON u.id = tm.user_id
			WHERE tm.tenant_id = t.id
			  AND tm.role IN ('owner', 'admin')
			  AND u.identity_issuer = $4
			  AND u.identity_subject = $5
		  )
		RETURNING t.id, t.name, t.email, t.status, t.customer_id, t.created_at, t.updated_at
	`, input.Name, input.Email, id, principal.Issuer, principal.Subject).Scan(
		&tenant.ID, &tenant.Name, &tenant.Email, &tenant.Status,
		&tenant.CustomerID, &tenant.CreatedAt, &tenant.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tenant{}, ErrNotFound
	}
	if err != nil {
		return Tenant{}, fmt.Errorf("tenant: update: %w", err)
	}
	return tenant, nil
}

func (r *Repository) Disable(ctx context.Context, principal auth.Principal, id uuid.UUID) error {
	if r == nil || r.pool == nil {
		return ErrUnavailable
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE tenants AS t
		SET status = 'disabled', updated_at = NOW()
		WHERE t.id = $1
		  AND t.status = 'active'
		  AND EXISTS (
			SELECT 1
			FROM tenant_members AS tm
			INNER JOIN users AS u ON u.id = tm.user_id
			WHERE tm.tenant_id = t.id
			  AND tm.role = 'owner'
			  AND u.identity_issuer = $2
			  AND u.identity_subject = $3
		  )
	`, id, principal.Issuer, principal.Subject)
	if err != nil {
		return fmt.Errorf("tenant: disable: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

package trunks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/hasher"
)

type Service struct {
	repo   *Repository
	db     *pgxpool.Pool
	outbox *outbox.Repository
	cipher *encryption.Cipher
}

func NewService(
	repo *Repository,
	db *pgxpool.Pool,
	cipher *encryption.Cipher,
) *Service {
	service := &Service{
		repo:   repo,
		db:     db,
		cipher: cipher,
	}
	if db != nil {
		service.outbox = outbox.NewRepository(sqlc.New(db))
	}
	return service
}

func (s *Service) Create(
	ctx context.Context,
	organizationID uuid.UUID,
	req CreateTrunk,
) (sqlc.Trunk, error) {
	if err := validateID(organizationID, "organization_id"); err != nil {
		return sqlc.Trunk{}, err
	}
	if err := normalizeCreate(&req); err != nil {
		return sqlc.Trunk{}, err
	}
	item, err := s.mutateTrunk(ctx, EventTrunkCreated, func(repo *Repository) (sqlc.Trunk, error) {
		return repo.Create(ctx, sqlc.CreateTrunkParams{
			ID:                 uuid.New(),
			OrganizationID:     organizationID,
			Host:               req.Host,
			Port:               req.Port,
			Transport:          req.Transport,
			CarrierID:          req.CarrierID,
			Name:               req.Name,
			Direction:          req.Direction,
			MaxCps:             req.MaxCPS,
			MaxConcurrentCalls: req.MaxConcurrentCalls,
			Codecs:             req.Codecs,
		})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Trunk{}, apperror.NewNotFound("carrier not found")
	}
	return item, writeError(err, "trunk could not be created")
}

func (s *Service) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.Trunk, error) {
	if err := validateFilters(req); err != nil {
		return nil, err
	}

	if err := validateID(organizationID, "organization_id"); err != nil {
		return nil, err
	}
	items, err := s.repo.List(ctx, organizationID, req)
	if err != nil {
		return nil, apperror.NewInternal("list trunks", err)
	}
	return items, nil
}

func (s *Service) Get(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (sqlc.Trunk, error) {
	if err := validateID(organizationID, "organization_id"); err != nil {
		return sqlc.Trunk{}, err
	}
	if err := validateID(id, "trunk_id"); err != nil {
		return sqlc.Trunk{}, err
	}
	item, err := s.repo.Get(ctx, organizationID, id)
	return item, readError(err, "trunk not found")
}

func (s *Service) Validate(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (ValidationResponse, error) {
	trunk, err := s.Get(ctx, organizationID, id)
	if err != nil {
		return ValidationResponse{}, err
	}

	result := ValidationResponse{
		Errors:   []string{},
		Warnings: []string{},
	}

	if trunk.OutboundAuthMethod == "digest" &&
		(trunk.AuthSecretCiphertext == nil || trunk.AuthRealm == nil) {
		result.Errors = append(
			result.Errors,
			"outbound digest credentials and realm are missing",
		)
	}

	if trunk.InboundEnabled {
		switch trunk.InboundAuthMethod {
		case "digest":
			if trunk.InboundSecretCiphertext == nil ||
				trunk.InboundRealm == nil {
				result.Errors = append(
					result.Errors,
					"inbound digest credentials and realm are missing",
				)
			}
		case "ip":
			auth, err := s.GetInboundAuth(
				ctx,
				organizationID,
				id,
			)
			if err != nil {
				return ValidationResponse{}, err
			}
			if len(auth.SourceIPs) == 0 {
				result.Errors = append(
					result.Errors,
					"inbound IP authentication requires at least one source CIDR",
				)
			}
		default:
			result.Errors = append(
				result.Errors,
				"inbound authentication method is invalid",
			)
		}
	}

	if trunk.Status != "active" {
		result.Warnings = append(result.Warnings, "trunk is disabled")
	}

	if trunk.Direction != "inbound" && trunk.HealthStatus == "unhealthy" {
		result.Errors = append(result.Errors, "trunk destination is unhealthy")
	}

	result.Valid = len(result.Errors) == 0
	return result, nil
}

func (s *Service) Update(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req UpdateTrunk,
) (sqlc.Trunk, error) {
	if _, err := s.Get(ctx, organizationID, id); err != nil {
		return sqlc.Trunk{}, err
	}
	if err := normalizeUpdate(&req); err != nil {
		return sqlc.Trunk{}, err
	}

	item, err := s.mutateTrunk(
		ctx,
		EventTrunkUpdated,
		func(repo *Repository) (sqlc.Trunk, error) {
			var codecs []string
			if req.Codecs != nil {
				codecs = *req.Codecs
			}
			item, err := repo.Update(ctx, sqlc.UpdateTrunkParams{
				Host:               req.Host,
				Port:               req.Port,
				Transport:          req.Transport,
				Name:               req.Name,
				Direction:          req.Direction,
				Status:             req.Status,
				InboundEnabled:     req.InboundEnabled,
				MaxCps:             req.MaxCPS,
				MaxConcurrentCalls: req.MaxConcurrentCalls,
				Codecs:             codecs,
				ID:                 id,
				OrganizationID:     organizationID,
			})
			if err != nil {
				return sqlc.Trunk{}, err
			}
			if item.InboundEnabled && (req.InboundEnabled != nil || req.Direction != nil) {
				if item.Direction == "outbound" {
					return sqlc.Trunk{}, apperror.NewConflict(
						"outbound-only trunks cannot enable inbound traffic",
					)
				}
				if item.InboundAuthMethod == "ip" {
					auth, err := repo.GetInboundAuth(ctx, organizationID, id)
					if err != nil {
						return sqlc.Trunk{}, err
					}
					if len(auth.SourceIps) == 0 {
						return sqlc.Trunk{}, apperror.NewConflict(
							"configure inbound authentication before enabling inbound traffic",
						)
					}
				}
			}
			return item, nil
		},
	)
	return item, writeError(err, "trunk not found")
}

func (s *Service) Delete(
	ctx context.Context,
	organizationID, id uuid.UUID,
) error {
	item, err := s.Get(ctx, organizationID, id)
	if err != nil {
		return err
	}
	if item.Status == "disabled" {
		return nil
	}

	_, err = s.mutateTrunk(
		ctx,
		EventTrunkDisabled,
		func(repo *Repository) (sqlc.Trunk, error) {
			return repo.Disable(ctx, organizationID, id)
		},
	)
	return writeError(err, "trunk not found")
}

func (s *Service) SetOutboundAuth(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req AuthRequest,
) error {
	if err := normalizeAuth(&req, false); err != nil {
		return err
	}
	if _, err := s.Get(ctx, organizationID, id); err != nil {
		return err
	}
	if req.Method == "none" {
		return s.repo.ClearOutbound(ctx, organizationID, id)
	}
	if s.cipher == nil {
		return apperror.NewServiceUnavailable(
			"trunk credential store is unavailable",
			nil,
		)
	}

	encrypted, err := s.cipher.EncryptForScope(
		credentialScope(organizationID, id, "outbound"),
		*req.Secret,
	)
	if err != nil {
		return apperror.NewInternal(
			"encrypt outbound trunk credential",
			err,
		)
	}

	return s.repo.SetOutboundDigest(
		ctx,
		organizationID,
		id,
		*req.Username,
		*req.Realm,
		encrypted,
		hasher.ComputeHA1MD5(
			*req.Username,
			*req.Realm,
			*req.Secret,
		),
	)
}

func (s *Service) ClearOutboundAuth(
	ctx context.Context,
	organizationID, id uuid.UUID,
) error {
	if _, err := s.Get(ctx, organizationID, id); err != nil {
		return err
	}
	return s.repo.ClearOutbound(ctx, organizationID, id)
}

func (s *Service) GetInboundAuth(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (InboundAuthResponse, error) {
	auth, err := s.repo.GetInboundAuth(ctx, organizationID, id)
	if err != nil {
		return InboundAuthResponse{}, readError(err, "trunk not found")
	}
	return InboundAuthResponse{
		Method:    auth.Method,
		Username:  auth.Username,
		Realm:     auth.Realm,
		SourceIPs: auth.SourceIps,
	}, nil
}

func (s *Service) SetInboundAuth(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req InboundAuthRequest,
) error {
	if err := normalizeAuth(&req.AuthRequest, true); err != nil {
		return err
	}
	sourceIPs, err := normalizeSourceIPs(req.Method, req.SourceIPs)
	if err != nil {
		return err
	}

	var encrypted, ha1 string
	if req.Method == "digest" {
		if s.cipher == nil {
			return apperror.NewServiceUnavailable("trunk credential store is unavailable", nil)
		}
		encrypted, err = s.cipher.EncryptForScope(credentialScope(organizationID, id, "inbound"), *req.Secret)
		if err != nil {
			return apperror.NewInternal("encrypt inbound trunk credential", err)
		}
		ha1 = hasher.ComputeHA1MD5(*req.Username, *req.Realm, *req.Secret)
	}

	_, err = s.mutateTrunk(ctx, EventTrunkUpdated, func(repo *Repository) (sqlc.Trunk, error) {
		var err error
		// Updating the trunk first serializes replacements for that trunk.
		if req.Method == "ip" {
			err = repo.SetInboundIP(ctx, organizationID, id)
		} else {
			err = repo.SetInboundDigest(ctx, organizationID, id, *req.Username, *req.Realm, encrypted, ha1)
		}
		if err != nil {
			return sqlc.Trunk{}, err
		}
		item, err := repo.Get(ctx, organizationID, id)
		if err != nil {
			return sqlc.Trunk{}, err
		}
		if err := repo.DeleteSourceIPs(ctx, organizationID, id); err != nil {
			return sqlc.Trunk{}, err
		}
		for _, cidr := range sourceIPs {
			if _, err := repo.CreateSourceIP(ctx, organizationID, id, cidr); err != nil {
				return sqlc.Trunk{}, err
			}
		}
		return item, nil
	})
	return writeError(err, "update inbound authentication")
}

func (s *Service) mutateTrunk(
	ctx context.Context,
	eventType EventType,
	mutation func(*Repository) (sqlc.Trunk, error),
) (sqlc.Trunk, error) {
	if s.db == nil || s.outbox == nil {
		return sqlc.Trunk{}, fmt.Errorf(
			"trunk database is required for domain events",
		)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return sqlc.Trunk{}, fmt.Errorf(
			"begin trunk transaction: %w",
			err,
		)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	item, err := mutation(s.repo.WithTx(tx))
	if err != nil {
		return sqlc.Trunk{}, err
	}

	if err := s.insertEvent(
		ctx,
		tx,
		eventType,
		item,
		response(item),
	); err != nil {
		return sqlc.Trunk{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return sqlc.Trunk{}, fmt.Errorf(
			"commit trunk transaction: %w",
			err,
		)
	}
	return item, nil
}

func (s *Service) insertEvent(
	ctx context.Context,
	tx pgx.Tx,
	eventType EventType,
	trunk sqlc.Trunk,
	resource any,
) error {
	if _, err := s.outbox.WithTx(tx).Insert(ctx, outbox.Event{
		Subject:       string(eventType),
		AggregateType: "trunk",
		AggregateID:   trunk.ID,
		Payload: Event{
			EventType:      eventType,
			OrganizationID: trunk.OrganizationID,
			TrunkID:        trunk.ID,
			Resource:       resource,
			OccurredAt:     time.Now().UTC(),
		},
		Headers: map[string]string{
			"event_type":      string(eventType),
			"organization_id": trunk.OrganizationID.String(),
			"schema_version":  "1",
		},
	}); err != nil {
		return fmt.Errorf("insert trunk outbox event: %w", err)
	}
	return nil
}

func credentialScope(
	organizationID, trunkID uuid.UUID,
	direction string,
) string {
	return fmt.Sprintf(
		"organization:%s:trunk:%s:%s",
		organizationID,
		trunkID,
		direction,
	)
}

func readError(err error, message string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound(message)
	}
	return apperror.NewInternal(message, err)
}

func writeError(err error, message string) error {
	if err == nil {
		return nil
	}
	var appErr *apperror.AppError
	if errors.As(err, &appErr) {
		return appErr
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return apperror.NewConflict("trunk resource already exists")
		case "23503", "23514", "23502":
			return apperror.NewBadRequest(message)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound(message)
	}
	return apperror.NewInternal(message, err)
}

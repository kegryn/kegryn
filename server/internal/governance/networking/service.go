package networking

import (
	"context"
	"errors"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) Create(ctx context.Context, organizationID uuid.UUID, req CreateRequest) (Policy, error) {
	if organizationID == uuid.Nil {
		return Policy{}, apperror.NewBadRequest("organization_id is required")
	}
	req, prefix, err := validateCreate(req)
	if err != nil {
		return Policy{}, err
	}
	value, err := s.repo.Create(ctx, organizationID, req, prefix)
	if err != nil {
		if isUniqueViolation(err) {
			return Policy{}, apperror.NewConflict("network policy name or CIDR already exists")
		}
		return Policy{}, apperror.NewInternal("create network policy", err)
	}
	return value, nil
}

func (s *Service) List(ctx context.Context, organizationID uuid.UUID) ([]Policy, error) {
	if organizationID == uuid.Nil {
		return nil, apperror.NewBadRequest("organization_id is required")
	}
	values, err := s.repo.List(ctx, organizationID)
	if err != nil {
		return nil, apperror.NewInternal("list network policies", err)
	}
	return values, nil
}

func (s *Service) Allows(ctx context.Context, organizationID uuid.UUID, address netip.Addr) (bool, error) {
	if organizationID == uuid.Nil {
		return false, apperror.NewBadRequest("organization_id is required")
	}
	if !address.IsValid() {
		return false, apperror.NewBadRequest("source address is required")
	}
	policies, err := s.repo.List(ctx, organizationID)
	if err != nil {
		return false, apperror.NewInternal("list network policies", err)
	}
	return Allows(policies, address.Unmap()), nil
}

func (s *Service) Update(
	ctx context.Context,
	organizationID, id uuid.UUID,
	req UpdateRequest,
) (Policy, error) {
	if organizationID == uuid.Nil || id == uuid.Nil {
		return Policy{}, apperror.NewBadRequest("organization and policy ids are required")
	}
	req, prefix, err := validateUpdate(req)
	if err != nil {
		return Policy{}, err
	}
	value, err := s.repo.Update(ctx, organizationID, id, req, prefix)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Policy{}, apperror.NewNotFound("network policy not found")
		}
		if isUniqueViolation(err) {
			return Policy{}, apperror.NewConflict("network policy name or CIDR already exists")
		}
		return Policy{}, apperror.NewInternal("update network policy", err)
	}
	return value, nil
}

func (s *Service) Delete(ctx context.Context, organizationID, id uuid.UUID) error {
	if organizationID == uuid.Nil || id == uuid.Nil {
		return apperror.NewBadRequest("organization and policy ids are required")
	}
	if _, err := s.repo.Get(ctx, organizationID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.NewNotFound("network policy not found")
		}
		return apperror.NewInternal("get network policy", err)
	}
	if err := s.repo.Delete(ctx, organizationID, id); err != nil {
		return apperror.NewInternal("delete network policy", err)
	}
	return nil
}

// Allows applies deterministic policy precedence: a matching deny always wins;
// otherwise a matching allow permits access. When any active allow rule exists,
// unmatched addresses are denied. With deny-only or no active rules, unmatched
// addresses are allowed.
func Allows(policies []Policy, address netip.Addr) bool {
	hasAllow := false
	matchedAllow := false
	for _, policy := range policies {
		if policy.Status != StatusActive {
			continue
		}
		if policy.Action == ActionAllow {
			hasAllow = true
		}
		if !normalizePrefix(policy.SourceCIDR).Contains(address) {
			continue
		}
		if policy.Action == ActionDeny {
			return false
		}
		if policy.Action == ActionAllow {
			matchedAllow = true
		}
	}
	if matchedAllow {
		return true
	}
	return !hasAllow
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

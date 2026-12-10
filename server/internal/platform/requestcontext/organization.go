package requestcontext

import (
	"context"

	"github.com/google/uuid"
)

type organizationIDKey struct{}

func WithOrganizationID(ctx context.Context, organizationID uuid.UUID) context.Context {
	return context.WithValue(ctx, organizationIDKey{}, organizationID)
}

func OrganizationIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	organizationID, ok := ctx.Value(organizationIDKey{}).(uuid.UUID)
	return organizationID, ok && organizationID != uuid.Nil
}

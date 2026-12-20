package authn

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type contextKey struct{}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(contextKey{}).(Principal)
	if !ok || !principal.IsValid() {
		return Principal{}, false
	}

	return principal, true
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return uuid.Nil, false
	}

	return principal.UserID()
}

func RequireUserID(ctx context.Context) (uuid.UUID, error) {
	userID, ok := UserIDFromContext(ctx)
	if !ok || userID == uuid.Nil {
		return uuid.Nil, apperror.NewUnauthorized("authentication required")
	}

	return userID, nil
}

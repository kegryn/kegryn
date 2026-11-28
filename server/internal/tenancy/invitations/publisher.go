package invitations

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Publisher records invitation-created events in the caller's transaction.
type Publisher interface {
	PublishInvitationCreated(
		ctx context.Context,
		tx pgx.Tx,
		invitation Invitation,
		token string,
	) error
}

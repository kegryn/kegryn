package invitations

import "context"

// Publisher delivers invitation-created events to the configured delivery system.
type Publisher interface {
	PublishInvitationCreated(
		ctx context.Context,
		invitation Invitation,
		token string,
	) error
}

package recovery

import "github.com/kegryn/kegryn/server/internal/database/sqlc"

func validateProof(flow sqlc.AuthFlow) error {
	if flow.State != "recovery" || !flow.VerifiedAt.Valid || flow.UserID == nil {
		return ErrProofRequired
	}
	return nil
}

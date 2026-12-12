package tools

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
)

// Execute returns the call state captured when PostgreSQL consumed the grant.
// The only registered operation, call_status.read, takes an empty JSON object.
func (g *Gateway) Execute(ctx context.Context, token string, arguments []byte) ([]byte, error) {
	if string(arguments) != "{}" {
		return nil, authorization.ErrDenied
	}
	row, err := g.Consume(ctx, token, arguments)
	if err != nil {
		return nil, authorization.ErrDenied
	}

	result, err := json.Marshal(map[string]string{"state": row.CallState})
	// Record the outcome even if the caller disconnected after consumption.
	audit, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_, auditErr := g.queries.CompleteToolInvocation(audit, sqlc.CompleteToolInvocationParams{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		Succeeded:      err == nil,
	})
	return result, errors.Join(err, auditErr)
}

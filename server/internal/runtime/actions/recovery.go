package actions

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// Recover finalizes abandoned decisions without repeating a dispatch. The
// dispatch age threshold exceeds the connector and control RPC deadlines.
func Recover(ctx context.Context, db sqlc.DBTX) error {
	_, err := db.Exec(ctx, `WITH stale AS (
 SELECT id FROM tool_invocations
 WHERE (state='pending' AND created_at<statement_timestamp()-interval '30 seconds')
 OR (state='authorized' AND expires_at<=statement_timestamp())
 OR (state='executing' AND consumed_at<statement_timestamp()-interval '30 seconds')
 ORDER BY created_at LIMIT 100 FOR UPDATE SKIP LOCKED
 )
 UPDATE tool_invocations i SET completed_at=clock_timestamp(),
 state=CASE i.state WHEN 'authorized' THEN 'expired' WHEN 'executing' THEN 'unknown' ELSE 'denied' END
 FROM stale WHERE i.id=stale.id`)
	return err
}

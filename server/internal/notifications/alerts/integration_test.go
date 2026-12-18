package alerts_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/platform/webhooks"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/internal/security/token"
	"github.com/kegryn/kegryn/server/internal/tenancy"
	"github.com/kegryn/kegryn/server/internal/tenancy/credentials"
	"github.com/kegryn/kegryn/server/internal/tenancy/invitations"
)

func TestOrganizationAlerts(t *testing.T) {
	ctx := t.Context()
	db := testdb.Fresh(t, "../../../migrations")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(stmt string, args ...any) { t.Helper(); _, err := db.Exec(ctx, stmt, args...); must(err) }
	cipher, err := encryption.New(strings.Repeat("A", 43))
	must(err)
	const console = "https://console.example.com"
	queue := email.NewService(cipher)
	notices := alerts.New(queue, console)
	q := sqlc.New(db)
	module := tenancy.New(db, q, nil)
	module.ConfigureEmail(db, queue, console+"/accept", notices)
	org, owner, member := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO organizations(id,name) VALUES ($1,'Organization')", org)
	exec(`INSERT INTO users(id,email,email_verified_at) VALUES
 ($1,'owner@example.com',now()),($2,'member@example.com',now()),(gen_random_uuid(),'unverified@example.com',NULL)`, owner, member)
	exec(`INSERT INTO organization_members(organization_id,user_id,role)
 SELECT $1,id,CASE WHEN id=$2 THEN 'owner' ELSE 'member' END FROM users WHERE id<>$3`, org, owner, member)
	exec("INSERT INTO billing_accounts(organization_id) VALUES($1)", org)
	exec(
		`INSERT INTO billing_contracts VALUES($1,now()-interval '1 hour',now()+interval '1 hour',250,10,30,500,1000)`,
		org,
	)
	raw := strings.Repeat("a", 64)
	exec(`INSERT INTO organization_invitations(organization_id,invited_by,email,token_hash,expires_at)
 VALUES($1,$2,'member@example.com',$3,now()+interval '1 hour')`, org, owner, token.Hash(raw))
	invites := invitations.NewService(
		invitations.NewRepository(db),
		queue,
		console+"/accept",
		entitlements.NewService(db),
	)
	invites.Alerts = notices
	must(invites.Accept(ctx, member, raw))
	if err := invites.Accept(ctx, member, raw); err == nil {
		t.Fatal("invitation replay succeeded")
	}
	tokens := module.Credentials.Repository
	token, err := tokens.Create(
		ctx,
		credentials.CreateInput{OrganizationID: org, CreatedBy: owner, Name: "Test", Scopes: []string{"calls:read"}},
		"hash",
		"prefix",
	)
	must(err)
	for range 2 {
		must(tokens.Disable(ctx, org, token.ID, owner))
		_, err := module.Members.Repository.UpdateRole(
			ctx,
			sqlc.UpdateMemberRoleParams{OrganizationID: org, UserID: member, ActorUserID: owner, Role: "admin"},
		)
		must(err)
	}
	hooks := webhooks.NewRepository(q)
	hooks.ConfigureAlerts(db, notices)
	endpoint := uuid.New()
	exec(`INSERT INTO webhook_endpoints(id,organization_id,url,signing_secret,subscribed_events)
 VALUES ($1,$2,'https://example.com/private','secret',ARRAY['call.started'])`, endpoint, org)
	for range 3 {
		id := uuid.New()
		exec(
			`INSERT INTO webhook_events(id,organization_id,event_type,object_type,payload,occurred_at) VALUES($1,$2,'call.started','call','{}',now())`,
			id,
			org,
		)
		exec(
			`INSERT INTO webhook_deliveries(id,event_id,endpoint_id,locked_at,locked_by) VALUES($1,$1,$2,now(),'worker')`,
			id,
			endpoint,
		)
		must(hooks.MarkDeliveryFailed(ctx, "worker", id, webhooks.DeliveryAttempt{}, 2))
	}
	remove := sqlc.DisableOrganizationMemberParams{OrganizationID: org, UserID: member, ActorUserID: owner}
	must(module.Members.Repository.Disable(ctx, remove))
	if err := module.Members.Repository.Disable(ctx, remove); err == nil {
		t.Fatal("duplicate removal succeeded")
	}
	must(module.Organizations.Repository.Delete(ctx, org))
	var got string
	must(
		db.QueryRow(ctx, `SELECT string_agg(split_part(recipient,'@',1)||':'||template,',' ORDER BY template) FROM email_deliveries`).
			Scan(&got),
	)
	if got != "owner:invitation-accepted,member:member-removed,owner:organization-deleted,member:role-changed,owner:security-alert,owner:security-alert,owner:webhook-disabled" {
		t.Fatalf("unexpected deliveries %q", got)
	}
}

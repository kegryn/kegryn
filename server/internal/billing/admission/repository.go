package admission

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// The caller already owns the session row. Moving money into escrow
// changes spendability only. Ledger entries are posted on consumption.
func reserve(ctx context.Context, tx pgx.Tx, s sqlc.RuntimeSession, charged int64) error {
	funds := wallet.NewService(entitlements.NewService(tx))
	b, plan, err := funds.Available(ctx, tx, s.OrganizationID)
	if err != nil {
		return err
	}
	m, p, err := b.Split(leaseSeconds * plan.RuntimeSecondMicros)
	if err != nil {
		return err
	}
	if err = wallet.Debit(ctx, tx, s.OrganizationID, m, p); err != nil {
		return err
	}
	end := b.Now.Add(leaseSeconds * time.Second)
	if s.StartedAt.Valid {
		end = s.StartedAt.Time.Add(time.Duration(charged+leaseSeconds) * time.Second)
	}
	return sqlc.New(tx).CreateBillingReservation(ctx, sqlc.CreateBillingReservationParams{
		OrganizationID:  s.OrganizationID,
		CallID:          s.CallID,
		SessionID:       s.ID,
		Generation:      s.Generation,
		UnitPriceMicros: plan.RuntimeSecondMicros,
		ChargedSeconds:  charged,
		MonthlyMicros:   m,
		PrepaidMicros:   p,
		ExpiresAt:       pgconv.TimeToTimestamptz(end),
		GrantEnd: pgtype.Timestamptz{
			Time:  b.Expires,
			Valid: m > 0,
		},
	})
}

// TrafficDenied distinguishes a policy refusal from a database outage.
func TrafficDenied(err error) bool {
	var dbErr *pgconn.PgError
	return errors.As(err, &dbErr) && dbErr.Code == "K0001"
}

// Commit the worker and all configured model costs with the initial wallet hold.
// Subsequent renewals check suspension and the original deadline without charging again.
func commitRuntime(ctx context.Context, q *sqlc.Queries, s sqlc.RuntimeSession) error {
	type model struct {
		Provider     string `json:"provider"`
		CredentialID string `json:"credential_id"`
	}
	var models struct{ STT, LLM, TTS model }
	if err := json.Unmarshal(s.ModelConfiguration, &models); err != nil {
		return err
	}
	stages := []struct {
		stage string
		ref   model
	}{
		{"runtime", model{Provider: "runtime"}},
		{"stt", models.STT},
		{"llm", models.LLM},
		{"tts", models.TTS},
	}
	for _, item := range stages {
		if item.ref.Provider == "" {
			continue
		}
		provider := item.ref.Provider
		if item.stage != "runtime" {
			if item.ref.CredentialID != "" {
				id, err := uuid.Parse(item.ref.CredentialID)
				if err != nil {
					return err
				}
				customerFunded, err := q.CustomerFundsModel(ctx, sqlc.CustomerFundsModelParams{
					ID:             id,
					OrganizationID: s.OrganizationID,
					Provider:       provider,
				})
				if err != nil {
					return err
				}
				if !customerFunded {
					return wallet.ErrFunds
				}
				continue
			}
			provider = "model:" + strings.ToLower(strings.TrimSpace(item.ref.Provider))
		}
		_, err := q.CommitRuntimeTraffic(ctx, sqlc.CommitRuntimeTrafficParams{
			ID:             s.CallID,
			OrganizationID: s.OrganizationID,
			OperationID:    s.ID,
			Stage:          item.stage + ":" + strconv.FormatInt(s.Generation, 10),
			Provider:       provider,
		})
		if TrafficDenied(err) || errors.Is(err, pgx.ErrNoRows) {
			return wallet.ErrFunds
		}
		if err != nil {
			return err
		}
	}
	return nil
}

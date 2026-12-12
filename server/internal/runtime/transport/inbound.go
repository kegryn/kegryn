package transport

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
)

type txStarter interface {
	Begin(context.Context) (pgx.Tx, error)
}

// Serialize admission on the authenticated trunk before evaluating both
// limits. Commit the call and pinned pending session before network I/O.
func (m *mediaServer) OfferInbound(
	ctx context.Context,
	r *pb.InboundOffer,
) (*pb.StartSessionResponse, error) {
	id, idErr := uuid.Parse(r.Id)
	trunk, trunkErr := uuid.Parse(r.TrunkId)
	if idErr != nil || trunkErr != nil || id == uuid.Nil || !validRelayPort(r.RelayPort) {
		return nil, denied
	}
	if len(r.SipCallId) == 0 || len(r.SipCallId) > 512 || len(r.FromUri) > 1024 {
		return nil, denied
	}

	tx, err := m.db.Begin(ctx)
	if err != nil {
		return nil, unavailable
	}
	defer tx.Rollback(ctx)
	q := m.q.WithTx(tx)
	if _, err = q.LockVoiceTrunk(ctx, sqlc.LockVoiceTrunkParams{ID: trunk}); err != nil {
		return nil, denied
	}
	route, err := q.RouteVoiceCall(ctx, sqlc.RouteVoiceCallParams{
		Number:  r.Number,
		TrunkID: trunk,
	})
	if err != nil {
		return nil, denied
	}
	err = q.RingVoiceCall(ctx, sqlc.RingVoiceCallParams{
		ID:             id,
		TrunkID:        trunk,
		OrganizationID: route.OrganizationID,
		FromUri:        r.FromUri,
		ToUri:          "tel:" + r.Number,
		SipCallID:      r.SipCallId,
	})
	if err != nil {
		return nil, denied
	}
	err = sessions.Ensure(ctx, tx, sqlc.EnsureRuntimeSessionParams{
		SessionID:      id,
		CallID:         id,
		OrganizationID: route.OrganizationID,
		AgentVersionID: route.AgentVersionID,
	})
	if err != nil || tx.Commit(ctx) != nil {
		return nil, unavailable
	}
	response, err := m.Attach(ctx, &pb.AttachRequest{
		SessionId:      id.String(),
		CallId:         id.String(),
		OrganizationId: route.OrganizationID.String(),
		AgentVersionId: route.AgentVersionID.String(),
		RelayPort:      r.RelayPort,
	})
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_, _ = m.q.FinishVoiceCall(cleanup, sqlc.FinishVoiceCallParams{
			ID:        id,
			SipCallID: r.SipCallId,
		})
	}
	return response, err
}

func (m *mediaServer) ObserveInbound(
	ctx context.Context,
	r *pb.InboundEvent,
) (*pb.InboundStatus, error) {
	id, err := uuid.Parse(r.Id)
	if err != nil || r.SipCallId == "" {
		return nil, denied
	}
	if r.Ended {
		_, err = m.q.FinishVoiceCall(ctx, sqlc.FinishVoiceCallParams{
			ID:        id,
			SipCallID: r.SipCallId,
		})
		if err != nil {
			return nil, unavailable
		}
		row, err := m.q.EndedInboundSession(ctx, sqlc.EndedInboundSessionParams{
			ID:        id,
			SipCallID: r.SipCallId,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, denied
		}
		if err != nil {
			return nil, unavailable
		}
		switch row.State {
		case "pending", "starting", "active", "stopping":
			if err := m.controller.Stop(ctx, row.OrganizationID.String(), row.ID.String(), row.Generation); err != nil {
				return nil, unavailable
			}
		}
		return &pb.InboundStatus{}, nil
	}
	if r.Confirmed {
		_, err = m.q.ConfirmVoiceCall(ctx, sqlc.ConfirmVoiceCallParams{
			ID:        id,
			SipCallID: r.SipCallId,
		})
		if err != nil {
			return nil, unavailable
		}
	}
	live, err := m.q.VoiceCallLive(ctx, sqlc.VoiceCallLiveParams{
		ID:        id,
		SipCallID: r.SipCallId,
	})
	if err != nil {
		return nil, unavailable
	}
	return &pb.InboundStatus{Live: live == 1}, nil
}

package calls

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Direction string

const (
	DirectionInbound  Direction = "inbound"
	DirectionOutbound Direction = "outbound"
)

type State string

const (
	StateInitiating State = "initiating"
	StateRinging    State = "ringing"
	StateAnswered   State = "answered"
	StateActive     State = "active"
	StateCompleted  State = "completed"
	StateFailed     State = "failed"
	StateCancelled  State = "cancelled"
)

type MediaState string

const (
	MediaStateActive MediaState = "active"
	MediaStateHeld   MediaState = "held"
)

type LifecycleEventType string

const (
	LifecycleInitiated LifecycleEventType = "initiated"
	LifecycleRinging   LifecycleEventType = "ringing"
	LifecycleAnswered  LifecycleEventType = "answered"
	LifecycleActive    LifecycleEventType = "active"
	LifecycleHeld      LifecycleEventType = "held"
	LifecycleResumed   LifecycleEventType = "resumed"
	LifecycleCompleted LifecycleEventType = "completed"
	LifecycleFailed    LifecycleEventType = "failed"
	LifecycleCancelled LifecycleEventType = "cancelled"
)

type LifecycleEvent struct {
	CallID       uuid.UUID
	SIPCallID    string
	Type         LifecycleEventType
	OccurredAt   time.Time
	HangupReason *string
}

type CreateRequest struct {
	FallbackTrunkIDs []uuid.UUID `json:"fallback_trunk_ids,omitempty"`
	TrunkID          *uuid.UUID  `json:"trunk_id,omitempty"`
	FromURI          string      `json:"from_uri"`
	ToURI            string      `json:"to_uri"`
	Privacy          bool        `json:"privacy,omitempty"`
	DTMFMode         string      `json:"dtmf_mode,omitempty"`
	MediaEncryption  string      `json:"media_encryption,omitempty"`

	Direction Direction `json:"-"`
	SIPCallID *string   `json:"-"`
}

type ListRequest struct {
	State         *string
	Direction     *string
	TrunkID       *uuid.UUID
	CreatedFrom   *time.Time
	CreatedBefore *time.Time

	Offset int32
	Limit  int32
}

type RouteAttribution struct {
	TrunkID         *uuid.UUID
	TrunkEndpointID *uuid.UUID
}

type CallResponse struct {
	ID              uuid.UUID  `json:"id"`
	OrganizationID  uuid.UUID  `json:"organization_id"`
	TrunkID         *uuid.UUID `json:"trunk_id,omitempty"`
	TrunkEndpointID *uuid.UUID `json:"trunk_endpoint_id,omitempty"`
	Direction       string     `json:"direction"`
	State           string     `json:"state"`
	MediaState      string     `json:"media_state"`
	FromURI         string     `json:"from_uri"`
	ToURI           string     `json:"to_uri"`
	SIPCallID       *string    `json:"sip_call_id,omitempty"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	AnsweredAt      *time.Time `json:"answered_at,omitempty"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	HangupReason    *string    `json:"hangup_reason,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func callResponse(call sqlc.Call) CallResponse {
	return CallResponse{
		ID:              call.ID,
		OrganizationID:  call.OrganizationID,
		TrunkID:         call.TrunkID,
		TrunkEndpointID: call.TrunkEndpointID,
		Direction:       call.Direction,
		State:           call.State,
		MediaState:      call.MediaState,
		FromURI:         call.FromUri,
		ToURI:           call.ToUri,
		SIPCallID:       call.SipCallID,
		StartedAt:       pgconv.TimestamptzToTimePtr(call.StartedAt),
		AnsweredAt:      pgconv.TimestamptzToTimePtr(call.AnsweredAt),
		EndedAt:         pgconv.TimestamptzToTimePtr(call.EndedAt),
		HangupReason:    call.HangupReason,
		CreatedAt:       pgconv.TimestamptzToTime(call.CreatedAt),
		UpdatedAt:       pgconv.TimestamptzToTime(call.UpdatedAt),
	}
}

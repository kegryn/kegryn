package calls

import (
	"time"

	"github.com/kegryn/kegryn/server/pkg/listquery"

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

type CreateCall struct {
	FallbackTrunkIDs []uuid.UUID `json:"fallback_trunk_ids,omitempty" nullable:"false" maxItems:"8" uniqueItems:"true"`
	TrunkID          *uuid.UUID  `json:"trunk_id,omitempty"                                                            format:"uuid"`
	FromURI          string      `json:"from_uri"`
	ToURI            string      `json:"to_uri"`
	Privacy          bool        `json:"privacy,omitempty"`
	DTMFMode         string      `json:"dtmf_mode,omitempty"                                                                         enum:"rfc2833,info,none"`
	MediaEncryption  string      `json:"media_encryption,omitempty"                                                                  enum:"none,sdes_srtp"`

	Direction Direction `json:"-"`
	SIPCallID *string   `json:"-"`
}

type ListRequest struct {
	listquery.Page
	State     *string
	Direction *string
	TrunkID   *uuid.UUID
}

type RouteAttribution struct {
	TrunkID         *uuid.UUID
	TrunkEndpointID *uuid.UUID
}

type CallResponse struct {
	ID              uuid.UUID  `json:"id"                          format:"uuid"`
	OrganizationID  uuid.UUID  `json:"organization_id"             format:"uuid"`
	TrunkID         *uuid.UUID `json:"trunk_id,omitempty"          format:"uuid"`
	TrunkEndpointID *uuid.UUID `json:"trunk_endpoint_id,omitempty" format:"uuid"`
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

type HangupResult struct {
	Message string `json:"message"`
}

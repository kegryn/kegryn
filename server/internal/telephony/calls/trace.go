package calls

import (
	"context"
	"crypto/sha256"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

func (s *Service) ExportTrace(ctx context.Context, org, id uuid.UUID) ([]byte, error) {
	if err := s.policy.CheckTraceExport(ctx, org); err != nil {
		return nil, err
	}
	call, err := s.Get(ctx, org, id)
	if err != nil {
		return nil, err
	}
	return callTrace(call)
}

// Build a stable lifecycle span from persisted timestamps. Never expose SIP
// addresses, media, credentials, or process-wide telemetry to a tenant.
func callTrace(call sqlc.Call) ([]byte, error) {
	if !call.StartedAt.Valid || !call.EndedAt.Valid || call.EndedAt.Time.Before(call.StartedAt.Time) {
		return nil, apperror.NewConflict("completed call timestamps required for trace export")
	}
	attr := func(k, v string) *common.KeyValue {
		return &common.KeyValue{Key: k, Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: v}}}
	}
	digest := sha256.Sum256([]byte("kegryn.call/" + call.ID.String()))
	span := &tracepb.Span{
		TraceId:           digest[:16],
		SpanId:            digest[16:24],
		Name:              "kegryn.call",
		Kind:              tracepb.Span_SPAN_KIND_INTERNAL,
		StartTimeUnixNano: uint64(call.StartedAt.Time.UnixNano()),
		EndTimeUnixNano:   uint64(call.EndedAt.Time.UnixNano()),
		Attributes: []*common.KeyValue{
			attr("call.id", call.ID.String()),
			attr("call.direction", call.Direction),
			attr("call.state", call.State),
		},
	}
	if call.AnsweredAt.Valid && !call.AnsweredAt.Time.Before(call.StartedAt.Time) && !call.AnsweredAt.Time.After(call.EndedAt.Time) {
		span.Events = []*tracepb.Span_Event{{Name: "answered", TimeUnixNano: uint64(call.AnsweredAt.Time.UnixNano())}}
	}
	batch := &tracepb.ResourceSpans{
		Resource:   &resource.Resource{Attributes: []*common.KeyValue{attr("service.name", "kegryn")}},
		ScopeSpans: []*tracepb.ScopeSpans{{Scope: &common.InstrumentationScope{Name: "kegryn.telephony"}, Spans: []*tracepb.Span{span}}},
	}
	return proto.Marshal(&collector.ExportTraceServiceRequest{ResourceSpans: []*tracepb.ResourceSpans{batch}})
}

package calls

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

func TestTraceOmitsAddressesAndRequiresCompletion(t *testing.T) {
	now := time.Now()
	ts := func(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
	c := sqlc.Call{ID: uuid.New(), FromUri: "private-source", ToUri: "private-target", StartedAt: ts(now), AnsweredAt: ts(now.Add(time.Second))}
	if _, err := callTrace(c); err == nil {
		t.Fatal("unfinished trace returned")
	}
	c.EndedAt = ts(now.Add(time.Minute))
	data, err := callTrace(c)
	if err != nil || bytes.Contains(data, []byte("private-")) {
		t.Fatal("invalid trace", err)
	}
	var batch collector.ExportTraceServiceRequest
	if err := proto.Unmarshal(data, &batch); err != nil {
		t.Fatal(err)
	}
	span := batch.ResourceSpans[0].ScopeSpans[0].Spans[0]
	if len(span.TraceId) != 16 || len(span.SpanId) != 8 || span.EndTimeUnixNano-span.StartTimeUnixNano != uint64(time.Minute) || len(span.Events) != 1 {
		t.Fatal("invalid lifecycle span")
	}
}

func TestFallbackTrunks(t *testing.T) {
	primary, other := uuid.New(), uuid.New()
	req := CreateRequest{FromURI: "a", ToURI: "b", TrunkID: &primary, FallbackTrunkIDs: []uuid.UUID{other}}
	if _, err := normalizeCreateRequest(req); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]uuid.UUID{{primary}, {uuid.Nil}, {other, other}, make([]uuid.UUID, 9)} {
		req.FallbackTrunkIDs = ids
		if _, err := normalizeCreateRequest(req); err == nil {
			t.Fatal("accepted invalid fallback", ids)
		}
	}
}

package email

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type testStore struct {
	deliveryStore
	ready    bool
	id, code string
	terminal bool
}

func (s *testStore) Ready(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return s.ready, nil }
func (s *testStore) Complete(_ context.Context, _, _ uuid.UUID, id string) error {
	s.id = id
	return nil
}
func (s *testStore) Fail(_ context.Context, _ Delivery, _ uuid.UUID, code string, terminal bool) error {
	s.code = code
	s.terminal = terminal
	return nil
}

func TestDelivery(t *testing.T) {
	cipher, err := encryption.New(strings.Repeat("A", 43))
	if err != nil {
		t.Fatal(err)
	}
	d := Delivery{ID: uuid.New(), Template: TemplateOrganizationInvitation, To: "to@example.com", ExpiresAt: time.Now().Add(time.Hour)}
	data, err := json.Marshal(Data{Organization: "Kegryn", Inviter: "Sam", Role: "member", AcceptURL: "https://example.com/join", ExpiresAt: d.ExpiresAt})
	if err != nil {
		t.Fatal(err)
	}
	d.Payload, err = cipher.EncryptForScope("email:"+d.ID.String(), string(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		sendErr  error
		id, code string
		terminal bool
	}{
		{"sent", nil, "msg", "", false},
		{"cancelled", nil, "", "", false},
		{"retry", errors.New("temporary"), "", "provider_error", false},
		{"rejected", reloop.ErrRejected, "", "provider_error", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &testStore{ready: tc.name != "cancelled"}
			job := DeliveryJob{store: store, cipher: cipher, renderer: NewRenderer(), send: func(ctx context.Context, to, subject, html, text string) (string, error) {
				if !store.ready || to != d.To || subject == "" || !strings.Contains(html, "https://example.com/join") || !strings.Contains(text, "https://example.com/join") {
					t.Fatal("unexpected send")
				}
				return "msg", tc.sendErr
			}}
			if err := job.deliver(context.Background(), d, uuid.New()); err != nil {
				t.Fatal(err)
			}
			if store.id != tc.id || store.code != tc.code || store.terminal != tc.terminal {
				t.Fatalf("unexpected outcome %+v", store)
			}
		})
	}
}

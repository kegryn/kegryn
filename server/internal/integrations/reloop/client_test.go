package reloop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSend(t *testing.T) {
	const from = "Kegryn <noreply@kegryn.com>"
	client, err := NewClient("test-key", from)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status   int
		body, id string
		rejected bool
	}{
		{200, `{"success":true,"messageId":"msg","id":"record"}`, "msg", false},
		{200, `{"success":true,"id":"record"}`, "record", false},
		{200, `{"success":false,"id":"record"}`, "", false},
		{422, `{"message":"invalid"}`, "", true},
		{429, `{}`, "", false},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					From, Subject, HTML, Text string
					To                        []string
				}
				if r.Method != "POST" || r.URL.Path != "/api/mail/v1/send" || r.Header.Get("x-api-key") != "test-key" || json.NewDecoder(r.Body).Decode(&body) != nil || body.From != from || len(body.To) != 1 || body.To[0] != "to@example.com" || body.Subject != "Subject" || body.HTML != "<p>Hello</p>" || body.Text != "Hello" {
					t.Error("unexpected Reloop request")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			client.options.BaseURL = srv.URL
			id, err := client.Send(context.Background(), "to@example.com", "Subject", "<p>Hello</p>", "Hello")
			if id != tc.id || (err != nil) != (tc.id == "") || errors.Is(err, ErrRejected) != tc.rejected {
				t.Fatalf("id=%q err=%v", id, err)
			}
		})
	}
}

func TestInvalidSender(t *testing.T) {
	if _, err := NewClient("test-key", "invalid"); err == nil {
		t.Fatal("accepted invalid RELOOP_FROM")
	}
}

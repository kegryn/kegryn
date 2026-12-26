package embeddings

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddingModelContract(t *testing.T) {
	for _, test := range []struct {
		name       string
		revision   string
		dimensions int
		wantError  bool
	}{
		{"expected model", Revision, Dimensions, false},
		{"different revision", "another-revision", Dimensions, true},
		{"wrong vector size", Revision, Dimensions - 1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/embeddings" {
					t.Errorf("unexpected method or path: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				var request struct {
					contract
					Task  string   `json:"task"`
					Texts []string `json:"texts"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Errorf("decode request: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if request.contract != expected || request.Task != "query" ||
					len(request.Texts) != 1 || request.Texts[0] != "What are your hours?" {
					t.Error("invalid model contract or query request")
				}
				response := struct {
					contract
					Vectors [][]float32 `json:"vectors"`
				}{
					contract: contract{Model, test.revision, Dimensions},
					Vectors:  [][]float32{make([]float32, test.dimensions)},
				}
				if err := json.NewEncoder(w).Encode(response); err != nil {
					t.Errorf("encode response: %v", err)
				}
			}))
			defer server.Close()
			client, err := New(strings.TrimPrefix(server.URL, "http://"))
			if err != nil {
				t.Fatal(err)
			}
			vector, err := client.Query(t.Context(), "What are your hours?")
			if (err != nil) != test.wantError || (!test.wantError && len(vector) != Dimensions) {
				t.Fatalf("got %d dimensions, error %v", len(vector), err)
			}
		})
	}
}

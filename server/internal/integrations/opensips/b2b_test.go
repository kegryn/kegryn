package opensips

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

func TestHangupInboundResolvesAgentLegAfterProxyMiss(t *testing.T) {
	var methods []string
	var methodsMu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		methodsMu.Lock()
		methods = append(methods, req.Method)
		methodsMu.Unlock()
		reply := Response{JSONRPC: "2.0", ID: req.ID}
		switch req.Method {
		case CommandTerminateDialog:
			reply.Error = &RPCError{Code: 404, Message: "Dialog Not Found"}
		case "b2b_entities:list":
			reply.Result = []map[string]string{
				{"callid": "other-leg", "logic_key": "8.0"},
				{"callid": "agent-leg", "logic_key": "17.1"},
			}
		case "b2b_logic:terminate_call":
			params, ok := req.Params.(map[string]any)
			if !ok || params["key"] != "17.1" {
				t.Errorf("terminate params = %v, want session 17.1", req.Params)
			}
			reply.Result = "OK"
		}
		if err := json.NewEncoder(w).Encode(reply); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	client, err := New(t.Context(), Config{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if err := client.HangupInbound(t.Context(), "agent-leg"); err != nil {
		t.Fatal(err)
	}
	want := []string{CommandTerminateDialog, "b2b_entities:list", "b2b_logic:terminate_call"}
	methodsMu.Lock()
	defer methodsMu.Unlock()
	if !slices.Equal(methods, want) {
		t.Fatalf("MI methods = %v, want %v", methods, want)
	}
}

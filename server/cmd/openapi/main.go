// Command openapi writes the migrated HTTP contracts without opening any connections.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing"
	billingwebhooks "github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/governance"
	"github.com/kegryn/kegryn/server/internal/identity"
	"github.com/kegryn/kegryn/server/internal/platform"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	runtimeapi "github.com/kegryn/kegryn/server/internal/runtime"
	"github.com/kegryn/kegryn/server/internal/telephony"
	"github.com/kegryn/kegryn/server/internal/tenancy"
	"github.com/kegryn/kegryn/server/internal/tenancy/invitations"
)

func main() {
	pass := func(h http.Handler) http.Handler { return h }
	access := func(string) func(http.Handler) http.Handler { return pass }
	router := chi.NewRouter()
	identity.RegisterRoutes(router, &identity.Module{}, pass)
	tenancy.RegisterRoutes(
		router,
		&tenancy.Module{Invitations: &invitations.Handler{}},
		pass,
		access,
		access,
	)
	platform.RegisterRoutes(router, &platform.Module{}, access)
	governance.RegisterRoutes(router, &governance.Module{}, access)
	billing.RegisterOperations(router, &billing.Module{}, access)
	billingwebhooks.RegisterRoutes(router, &billingwebhooks.Handler{})
	runtimeapi.RegisterRoutes(router, &runtimeapi.Module{}, access, access)
	telephony.RegisterRoutes(router, &telephony.Module{}, access, pass)
	data, err := json.MarshalIndent(httpapi.OpenAPI(), "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("openapi.json", append(data, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}

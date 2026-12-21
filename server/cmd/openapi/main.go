// Command openapi writes the migrated HTTP contracts without opening any connections.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity"
	"github.com/kegryn/kegryn/server/internal/tenancy/organization"
)

func main() {
	config := identity.Contracts()
	identity.RegisterRoutes(
		chi.NewRouter(),
		config,
		&identity.Module{},
		func(h http.Handler) http.Handler { return h },
	)
	organization.RegisterOperations(chi.NewRouter(), config, &organization.Handler{})
	data, err := json.MarshalIndent(config.OpenAPI, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("openapi.json", append(data, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}

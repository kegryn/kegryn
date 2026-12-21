// Command openapi writes the migrated HTTP contracts without opening any connections.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/tenancy/organization"
)

func main() {
	config := httpapi.New()
	organization.RegisterOperations(chi.NewRouter(), config, &organization.Handler{})
	data, err := json.MarshalIndent(config.OpenAPI, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("openapi.json", append(data, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}

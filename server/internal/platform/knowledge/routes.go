package knowledge

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/knowledge"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)

		httpapi.Route{
			ID:                "createKnowledgeCollection",
			Tag:               "Knowledge",
			Method:            http.MethodPost,
			Path:              "/",
			OrganizationToken: true,
			Input:             CreateKnowledgeRequest{},
			Output:            httpapi.Success[KnowledgeCollection]{},
			Status:            http.StatusCreated,
			Errors:            []int{409},
		}.RegisterOrganization(api, h.Create)

		httpapi.Route{
			ID:                "getKnowledgeCollection",
			Tag:               "Knowledge",
			Method:            http.MethodGet,
			Path:              "/{knowledge_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("knowledge_id")},
			Output:            httpapi.Success[KnowledgeCollection]{},
		}.RegisterOrganization(api, h.Get)
	})
}

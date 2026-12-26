package knowledge

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/knowledge"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)

		httpapi.Route{
			ID: "listKnowledgeCollections", Tag: "Knowledge", Method: http.MethodGet,
			Path: "/", OrganizationToken: true, Parameters: httpapi.PaginationParams(),
			Output: listquery.Result[KnowledgeCollection]{},
		}.RegisterOrganization(api, h.ListCollections)

		httpapi.Route{
			ID:                "listKnowledgeSources",
			Tag:               "Knowledge",
			Method:            http.MethodGet,
			Path:              "/{knowledge_id}/sources",
			OrganizationToken: true,
			Parameters: append(
				[]*huma.Param{httpapi.UUIDPath("knowledge_id")},
				httpapi.PaginationParams()...),
			Output: listquery.Result[SourceRevision]{},
		}.RegisterOrganization(api, h.ListSources)

		httpapi.Route{
			ID:                "listKnowledgeAgents",
			Tag:               "Knowledge",
			Method:            http.MethodGet,
			Path:              "/{knowledge_id}/agents",
			OrganizationToken: true,
			Parameters: append(
				[]*huma.Param{httpapi.UUIDPath("knowledge_id")},
				httpapi.PaginationParams()...),
			Output: listquery.Result[AgentAttachment]{},
		}.RegisterOrganization(api, h.ListAgents)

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

		httpapi.Route{
			ID: "uploadKnowledgePDF", Tag: "Knowledge", Method: http.MethodPost,
			Path: "/{knowledge_id}/sources", OrganizationToken: true,
			BinaryInputType: "application/pdf", Output: httpapi.Success[SourceRevision]{},
			Status: http.StatusCreated, Errors: []int{409, 413, 503},
			Parameters: []*huma.Param{
				httpapi.UUIDPath("knowledge_id"),
				{
					Name:     "name",
					In:       "query",
					Required: true,
					Schema:   &huma.Schema{Type: "string", MaxLength: new(255)},
				},
			},
		}.RegisterOrganization(api, h.UploadPDF)

		httpapi.Route{
			ID: "getKnowledgeSource", Tag: "Knowledge", Method: http.MethodGet,
			Path: "/{knowledge_id}/sources/{source_id}", OrganizationToken: true,
			Parameters: []*huma.Param{httpapi.UUIDPath("knowledge_id"), httpapi.UUIDPath("source_id")},
			Output:     httpapi.Success[SourceRevision]{},
		}.RegisterOrganization(api, h.GetSource)

		httpapi.Route{
			ID: "deleteKnowledgeSource", Tag: "Knowledge", Method: http.MethodDelete,
			Path: "/{knowledge_id}/sources/{source_id}", OrganizationToken: true,
			Parameters: []*huma.Param{httpapi.UUIDPath("knowledge_id"), httpapi.UUIDPath("source_id")},
			NoContent:  true,
		}.RegisterOrganization(api, h.DeleteSource)

		httpapi.Route{
			ID: "attachAgentKnowledge", Tag: "Knowledge", Method: http.MethodPut,
			Path: "/{knowledge_id}/agents/{agent_id}", OrganizationToken: true,
			Parameters: []*huma.Param{httpapi.UUIDPath("knowledge_id"), httpapi.UUIDPath("agent_id")},
			NoContent:  true,
		}.RegisterOrganization(api, h.Attach)

		httpapi.Route{
			ID: "detachAgentKnowledge", Tag: "Knowledge", Method: http.MethodDelete,
			Path: "/{knowledge_id}/agents/{agent_id}", OrganizationToken: true,
			Parameters: []*huma.Param{httpapi.UUIDPath("knowledge_id"), httpapi.UUIDPath("agent_id")},
			NoContent:  true,
		}.RegisterOrganization(api, h.Detach)
	})
}

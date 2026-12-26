package recordings

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/recordings"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)
		httpapi.Route{
			ID:                "listRecordings",
			Tag:               "Recordings",
			OrganizationToken: true,
			Method:            http.MethodGet,
			Path:              "/",
			Parameters: append(
				httpapi.PageParams("created_at", "status"),
				&huma.Param{
					Name:   "call_id",
					In:     "query",
					Schema: &huma.Schema{Type: "string", Format: "uuid"},
				},
				&huma.Param{
					Name: "status",
					In:   "query",
					Schema: &huma.Schema{
						Type: "string",
						Enum: []any{"reserved", "recording", "uploading", "completed", "failed"},
					},
				},
			),
			Output: listquery.Result[RecordingResponse]{},
		}.RegisterOrganization(api, h.List)

		httpapi.Route{
			ID:                "getRecording",
			Tag:               "Recordings",
			OrganizationToken: true,
			Method:            http.MethodGet,
			Path:              "/{id}",
			Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
			Output:            httpapi.Success[RecordingResponse]{},
		}.RegisterOrganization(api, h.Get)

		httpapi.Route{
			ID:                "getPlayback",
			Tag:               "Recordings",
			OrganizationToken: true,
			Method:            http.MethodGet,
			Path:              "/{id}/playback",
			Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
			Errors:            []int{409, 503},
			Output:            httpapi.Success[PlaybackResponse]{},
		}.RegisterOrganization(api, h.Playback)

		httpapi.Route{
			ID:                "streamRecording",
			Tag:               "Recordings",
			OrganizationToken: true,
			Method:            http.MethodGet,
			Path:              "/{id}/playback/content",
			Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
			Errors:            []int{409, 503},
			BinaryTypes:       []string{"audio/*", "application/octet-stream"},
		}.RegisterOrganization(api, h.PlaybackContent)

		httpapi.Route{
			ID:                "deleteRecording",
			Tag:               "Recordings",
			OrganizationToken: true,
			Method:            http.MethodDelete,
			Path:              "/{id}",
			Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
			Errors:            []int{409, 503},
			Output:            httpapi.Success[DeletionResult]{},
		}.RegisterOrganization(api, h.Delete)
	})
}

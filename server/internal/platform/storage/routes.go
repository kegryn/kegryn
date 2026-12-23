package storage

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, config huma.Config, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/storage"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, config, prefix)

		httpapi.Route{
			ID:                "listStorageIntegrations",
			Tag:               "Storage",
			Method:            http.MethodGet,
			Path:              "/",
			OrganizationToken: true,
			Output:            httpapi.Success[StorageList]{},
		}.RegisterOrganization(api, h.List)

		httpapi.Route{
			ID:                "createStorageIntegration",
			Tag:               "Storage",
			Method:            http.MethodPost,
			Path:              "/",
			OrganizationToken: true,
			Input:             CreateStorage{},
			Output:            httpapi.Success[Integration]{},
			Status:            http.StatusCreated,
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Create)

		httpapi.Route{
			ID:                "getStorageIntegration",
			Tag:               "Storage",
			Method:            http.MethodGet,
			Path:              "/{storage_integration_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("storage_integration_id")},
			Output:            httpapi.Success[Integration]{},
		}.RegisterOrganization(api, h.Get)

		httpapi.Route{
			ID:                "setRecordingPolicy",
			Tag:               "Storage",
			Method:            http.MethodPut,
			Path:              "/{storage_integration_id}/recording",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("storage_integration_id")},
			Input:             RecordingPolicy{},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.SetRecordingPolicy)

		httpapi.Route{
			ID:                "rotateStorageCredentials",
			Tag:               "Storage",
			Method:            http.MethodPut,
			Path:              "/{storage_integration_id}/credentials",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("storage_integration_id")},
			Input:             Credentials{},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.RotateCredentials)

		httpapi.Route{
			ID:                "testStorageIntegration",
			Tag:               "Storage",
			Method:            http.MethodPost,
			Path:              "/{storage_integration_id}/test",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("storage_integration_id")},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Test)
	})
}

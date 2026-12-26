package carriers

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/carriers"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)
		httpapi.Route{
			ID:                "createCarrier",
			Method:            http.MethodPost,
			Path:              "/",
			Tag:               "Carriers",
			OrganizationToken: true,
			Input:             CreateCarrier{},
			Output:            httpapi.Success[CarrierResponse]{},
			Status:            http.StatusCreated,
			Errors:            []int{404, 409},
		}.RegisterOrganization(api, h.Create)

		httpapi.Route{
			ID:                "getCarrier",
			Method:            http.MethodGet,
			Path:              "/{carrier_id}",
			Tag:               "Carriers",
			OrganizationToken: true,
			Output:            httpapi.Success[CarrierResponse]{},
			Parameters:        []*huma.Param{httpapi.UUIDPath("carrier_id")},
			Errors:            []int{404},
		}.RegisterOrganization(api, h.Get)

		httpapi.Route{
			ID:                "updateCarrier",
			Method:            http.MethodPatch,
			Path:              "/{carrier_id}",
			Tag:               "Carriers",
			OrganizationToken: true,
			Input:             UpdateCarrier{},
			Output:            httpapi.Success[CarrierResponse]{},
			Parameters:        []*huma.Param{httpapi.UUIDPath("carrier_id")},
			Errors:            []int{409},
		}.RegisterOrganization(api, h.Update)

		httpapi.Route{
			ID:                "deleteCarrier",
			Method:            http.MethodDelete,
			Path:              "/{carrier_id}",
			Tag:               "Carriers",
			OrganizationToken: true,
			NoContent:         true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("carrier_id")},
			Errors:            []int{409},
		}.RegisterOrganization(api, h.Delete)
	})
}

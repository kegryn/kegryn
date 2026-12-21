package authentication

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	handler *Handler,
	requireOrigin func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(requireOrigin), config, "")
	handler.RegisterAction(api, "startFlow", "/auth/flows", "start")
	handler.RegisterAction(api, "identifyFlow", "/auth/flows/identify", "identify")
	handler.RegisterAction(api, "selectMethod", "/auth/flows/method", "method")
	handler.RegisterAction(api, "authenticatePassword", "/auth/flows/password", "authenticate")
	handler.RegisterAction(api, "registerUser", "/auth/flows/register", "register")
	handler.RegisterAction(api, "cancelFlow", "/auth/flows/current", "cancel")
	httpapi.Route{
		ID:               "currentFlow",
		Method:           http.MethodGet,
		Path:             "/auth/flows/current",
		Tag:              "Authentication",
		Output:           AuthFlow{},
		NoContent:        true,
		Security:         "flow",
		OptionalSecurity: true,
		Errors:           []int{410},
	}.Register(api, handler.Current)
}

func (h *Handler) RegisterAction(api httpapi.MountedAPI, id, path, action string) {
	route := httpapi.Route{
		ID:       id,
		Method:   http.MethodPost,
		Path:     path,
		Tag:      "Authentication",
		Security: "flow",
		Output:   AuthFlow{},
		Errors:   []int{400, 409, 410, 422},
	}
	switch action {
	case "start":
		route.Security = ""
		bindAction(api, route, h, action, func(i StartFlow) Command { return Command{Email: i.Email} })
	case "identify":
		bindAction(
			api,
			route,
			h,
			action,
			func(i IdentifyFlow) Command { return Command{Version: i.Version, Email: i.Email} },
		)
	case "method":
		route.ErrorBodies = map[int]any{http.StatusInternalServerError: DeliveryFailure{}}
		bindAction(
			api,
			route,
			h,
			action,
			func(i SelectMethod) Command { return Command{Version: i.Version, Method: i.Method} },
		)
	case "authenticate", "reset":
		bindAction(
			api,
			route,
			h,
			action,
			func(i PasswordProof) Command { return Command{Version: i.Version, Password: i.Password} },
		)
	case "register":
		bindAction(
			api,
			route,
			h,
			action,
			func(i Registration) Command { return Command{Version: i.Version, Name: i.Name, Password: i.Password} },
		)
	case "verify":
		bindAction(
			api,
			route,
			h,
			action,
			func(i VerifyChallenge) Command { return Command{Version: i.Version, Code: i.Code} },
		)
	case "cancel", "otp", "resend", "recover":
		if action == "cancel" {
			route.Method = http.MethodDelete
		} else {
			route.ErrorBodies = map[int]any{http.StatusInternalServerError: DeliveryFailure{}}
		}
		bindAction(api, route, h, action, func(i FlowVersion) Command { return Command{Version: i.Version} })
	default:
		panic("unknown flow action")
	}
}

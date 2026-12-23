package users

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
	requireUser func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(requireOrigin, requireUser), config, "")
	httpapi.Route{
		ID:       "currentUser",
		Method:   http.MethodGet,
		Path:     "/users/me",
		Tag:      "Users",
		Security: "session",
		Output:   UserProfile{},
	}.Register(api, handler.Profile)
	httpapi.Route{
		ID:       "updateProfile",
		Method:   http.MethodPatch,
		Path:     "/users/me",
		Tag:      "Users",
		Security: "session",
		Input:    ProfileInput{},
		Output:   UserProfile{},
		Errors:   []int{400, 422},
	}.Register(api, handler.Profile)
	httpapi.Route{
		ID:       "deleteAccount",
		Method:   http.MethodDelete,
		Path:     "/users/me",
		Tag:      "Users",
		Security: "session",
		Errors:   []int{409},
	}.Register(api, handler.Delete)
	httpapi.Route{
		ID:       "changeEmail",
		Method:   http.MethodPost,
		Path:     "/users/email",
		Tag:      "Users",
		Security: "session",
		Input:    EmailInput{},
		Errors:   []int{400, 409, 422},
	}.Register(api, handler.ChangeEmail)
	httpapi.Route{
		ID:       "resendEmailChange",
		Method:   http.MethodPost,
		Path:     "/users/email/resend",
		Tag:      "Users",
		Security: "session",
		Errors:   []int{409},
	}.Register(api, handler.ResendEmail)
	httpapi.Route{
		ID:       "verifyEmailChange",
		Method:   http.MethodPost,
		Path:     "/users/email/verify",
		Tag:      "Users",
		Security: "session",
		Input:    VerificationInput{},
		Errors:   []int{400, 409},
	}.Register(api, handler.VerifyEmail)
}

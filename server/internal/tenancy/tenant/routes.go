package tenant

// import (
// 	"net/http"

// 	"github.com/go-chi/chi/v5"
// )

// func RegisterRoutes(
// 	router chi.Router,
// 	handler *Handler,
// 	authMiddleware func(http.Handler) http.Handler,
// ) {
// 	router.Route("/tenants", func(r chi.Router) {
// 		r.Use(authMiddleware)

// 		r.Post("/", handler.Create)
// 		r.Get("/", handler.List)
// 		r.Get("/{tenant_id}", handler.Get)
// 		r.Patch("/{tenant_id}", handler.Update)
// 		r.Delete("/{tenant_id}", handler.Delete)
// 	})
// }

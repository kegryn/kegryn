package server

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

func registerHealthRoutes(router chi.Router, modules *modules) {
	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := modules.postgres.Ping(ctx); err != nil {
			http.Error(w, "postgres unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := modules.valkey.Ping(ctx); err != nil {
			http.Error(w, "Valkey unavailable", http.StatusServiceUnavailable)
			return
		}
		if len(modules.workers) > 0 {
			ready := make(chan bool, len(modules.workers))
			for _, worker := range modules.workers {
				go func() {
					status, err := worker.GetStatus(ctx)
					ready <- err == nil && status.Ready()
				}()
			}
			available := false
			for range modules.workers {
				if <-ready {
					available = true
					break
				}
			}
			if !available {
				http.Error(w, "Python runtime unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	})
}

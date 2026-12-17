package recovery

import "net/http"

type Handler struct {
	Start http.HandlerFunc
	Reset http.HandlerFunc
}

func NewHandler(action func(string) http.HandlerFunc) *Handler {
	return &Handler{
		Start: action("recover"),
		Reset: action("reset"),
	}
}

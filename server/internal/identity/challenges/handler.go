package challenges

import "net/http"

type Handler struct {
	Create http.HandlerFunc
	Verify http.HandlerFunc
	Resend http.HandlerFunc
}

func NewHandler(action func(string) http.HandlerFunc) *Handler {
	return &Handler{
		Create: action("otp"),
		Verify: action("verify"),
		Resend: action("resend"),
	}
}

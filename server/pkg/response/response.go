package response

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type errorBody struct {
	Code string `json:"code"`
}

type errorResponse struct {
	Error errorBody `json:"error"`
}

// JSON writes value as a JSON response with the supplied HTTP status.
func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// NoContent writes a response without a body.
func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// ErrorCode writes an API error using an explicit HTTP status and error code.
// Use this when an endpoint has a stable, module-specific error code.
func ErrorCode(w http.ResponseWriter, status int, code string) {
	JSON(w, status, errorResponse{
		Error: errorBody{
			Code: code,
		},
	})
}

// Error writes an application error using the API error response format.
func Error(w http.ResponseWriter, err error) {
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr == nil {
		ErrorCode(w, http.StatusInternalServerError, string(apperror.CodeInternal))
		return
	}

	ErrorCode(w, statusForCode(appErr.Code), string(appErr.Code))
}

func statusForCode(code apperror.Code) int {
	switch code {
	case apperror.CodeInvalidArgument:
		return http.StatusBadRequest
	case apperror.CodeUnauthenticated:
		return http.StatusUnauthorized
	case apperror.CodePermissionDenied:
		return http.StatusForbidden
	case apperror.CodeNotFound:
		return http.StatusNotFound
	case apperror.CodeConflict:
		return http.StatusConflict
	case apperror.CodeFailedPrecondition:
		return http.StatusPreconditionFailed
	case apperror.CodeResourceExhausted:
		return http.StatusTooManyRequests
	case apperror.CodeUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

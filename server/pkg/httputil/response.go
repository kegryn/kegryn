package httputil

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/kegryn/kegryn/server/pkg/apperror"
)

// Response is the standard JSON envelope for API responses.
type Response struct {
	Success bool      `json:"success"`
	Data    any       `json:"data,omitempty"`
	Error   *ErrorObj `json:"error,omitempty"`
}

// ErrorObj describes an API error.
type ErrorObj struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// OK sends a 200 response with data.
func OK(w http.ResponseWriter, data any) {
	JSON(w, http.StatusOK, Response{
		Success: true,
		Data:    data,
	})
}

// Created sends a 201 response with data.
func Created(w http.ResponseWriter, data any) {
	JSON(w, http.StatusCreated, Response{
		Success: true,
		Data:    data,
	})
}

// Error sends an error response based on AppError.
func Error(w http.ResponseWriter, err error) {
	status, detail := ErrorDetails(err)
	JSON(w, status, Response{Error: &detail})
}

func ErrorDetails(err error) (int, ErrorObj) {
	status := http.StatusInternalServerError

	errObj := ErrorObj{
		Code:    "INTERNAL_ERROR",
		Message: "An unexpected error occurred",
	}

	if appErr, ok := errors.AsType[*apperror.AppError](err); ok {
		status = appErr.Status
		errObj.Code = appErr.Code
		errObj.Message = appErr.Message
	}

	return status, errObj
}

// JSON writes a JSON response.
func JSON(
	w http.ResponseWriter,
	status int,
	data any,
) {
	w.Header().Set(
		"Content-Type",
		"application/json",
	)

	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(data)
}

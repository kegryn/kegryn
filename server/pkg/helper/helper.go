package helper

import (
	"encoding/json"
	"net/http"

	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func DecodeJSON[T any](r *http.Request) (T, error) {
	var value T

	if err := json.NewDecoder(r.Body).Decode(&value); err != nil {
		return value, apperror.NewBadRequest("invalid request body")
	}

	return value, nil
}

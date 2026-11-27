package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const MaxRequestBodyBytes = 1 << 20

var (
	ErrInvalidJSON  = errors.New("httpx: invalid JSON request body")
	ErrBodyTooLarge = errors.New("httpx: request body too large")
)

// DecodeJSON decodes one JSON value from the request body.
// Unknown fields and trailing JSON values are rejected.
func DecodeJSON[T any](r *http.Request) (T, error) {
	var value T

	body, err := io.ReadAll(io.LimitReader(r.Body, MaxRequestBodyBytes+1))
	if err != nil {
		return value, err
	}
	if len(body) > MaxRequestBodyBytes {
		return value, ErrBodyTooLarge
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&value); err != nil {
		return value, errors.Join(ErrInvalidJSON, err)
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return value, ErrInvalidJSON
		}
		return value, errors.Join(ErrInvalidJSON, err)
	}

	return value, nil
}

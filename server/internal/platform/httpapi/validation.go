package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
)

// Decode accepts one non-null JSON value and rejects unrecognized fields.
func Decode[T any](w http.ResponseWriter, r *http.Request, limit int64) *T {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	var body *T
	if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil
	}
	return body
}

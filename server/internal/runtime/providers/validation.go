package providers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/kegryn/kegryn/server/pkg/apperror"
)

// DecodeModelConfiguration rejects unknown fields, including inline secrets.
func DecodeModelConfiguration(data []byte) (ModelConfiguration, error) {
	var cfg ModelConfiguration
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, errors.New("invalid model configuration")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return cfg, errors.New("invalid model configuration")
	}
	for _, ref := range []ModelReference{cfg.STT, cfg.LLM, cfg.TTS} {
		hasID := ref.CredentialID != ""
		hasLegacyRef := strings.TrimSpace(ref.CredentialRef) != ""
		if strings.TrimSpace(ref.Provider) == "" || strings.TrimSpace(ref.Model) == "" ||
			len(ref.Model) > 255 || hasID == hasLegacyRef {
			return cfg, errors.New("provider, model and credential reference are required")
		}
	}
	return cfg, nil
}

func validateCredential(req CredentialRequest) error {
	if len(req.Name) == 0 || len(req.Name) > 128 {
		return apperror.NewBadRequest("credential name required (maximum 128 bytes)")
	}
	if len(req.Provider) > 64 || strings.TrimSpace(req.Provider) == "" {
		return apperror.NewBadRequest("unsupported provider")
	}
	return validateKey(req.Key)
}

func validateKey(key string) error {
	if len(key) == 0 || len(key) > 8192 ||
		strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return apperror.NewBadRequest("invalid provider key")
	}
	return nil
}

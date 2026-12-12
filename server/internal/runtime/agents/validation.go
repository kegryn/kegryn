package agents

import (
	"encoding/json"
	"errors"
	"strings"
	"io"
	"bytes"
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
		if strings.TrimSpace(ref.Provider) == "" || strings.TrimSpace(ref.Model) == "" || strings.TrimSpace(ref.CredentialRef) == "" {
			return cfg, errors.New("provider, model and credential reference are required")
		}
	}
	return cfg, nil
}

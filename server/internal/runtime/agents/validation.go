package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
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

// Matches the streaming adapters registered by runtime/agent.py.
func supported(m ModelConfiguration) bool {
	return (m.STT.Provider == "deepgram" || m.STT.Provider == "assemblyai") &&
		(m.LLM.Provider == "openai" || m.LLM.Provider == "gemini") &&
		(m.TTS.Provider == "openai" || m.TTS.Provider == "deepgram")
}

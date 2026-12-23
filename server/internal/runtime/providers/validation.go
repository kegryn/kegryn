package providers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"

	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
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
	return cfg, validateModels(cfg)
}

func validateModels(cfg ModelConfiguration) error {
	for _, ref := range []ModelReference{cfg.STT, cfg.LLM, cfg.TTS} {
		hasID := ref.CredentialID != ""
		hasLegacyRef := strings.TrimSpace(ref.CredentialRef) != ""
		if strings.TrimSpace(ref.Provider) == "" || strings.TrimSpace(ref.Model) == "" ||
			len(ref.Model) > 255 || hasID == hasLegacyRef {
			return errors.New("provider, model and credential reference are required")
		}
	}
	return nil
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

func parseFilters(values url.Values) (ListRequest, error) {
	page, err := listquery.ParsePage(
		values,
		[]string{"created_at", "name", "provider", "verified_at"},
		"provider",
		"search",
	)
	if err != nil {
		return ListRequest{}, err
	}
	p := listquery.Parser{Values: values}
	req := ListRequest{
		Page:     page,
		Provider: p.Text("provider"),
	}
	if req.Provider != nil && len(*req.Provider) > 64 {
		return ListRequest{}, apperror.NewBadRequest("provider exceeds 64 bytes")
	}
	return req, p.Err
}

func parseCatalogFilters(values url.Values) (CatalogRequest, error) {
	if values.Has("from") || values.Has("to") {
		return CatalogRequest{}, apperror.NewBadRequest("provider catalog does not support date filters")
	}
	page, err := listquery.ParsePage(values, []string{"name"}, "role", "search")
	if err != nil {
		return CatalogRequest{}, err
	}
	p := listquery.Parser{Values: values}
	role := p.Text("role")
	if err := listquery.Enum("role", role, "stt", "llm", "tts"); err != nil {
		return CatalogRequest{}, err
	}
	return CatalogRequest{
		Page: page,
		Role: role,
	}, p.Err
}

package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"golang.org/x/net/websocket"
)

var errRejectedCredential = apperror.NewBadRequest("provider rejected credential or permissions")

type model = sqlc.ListCredentialModelsRow

type verifier struct {
	client *http.Client
}

func newVerifier() verifier {
	return verifier{client: &http.Client{
		Timeout: 5 * time.Second,
		// A redirect must never forward a customer credential to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func unavailable() error {
	return apperror.NewServiceUnavailable("provider verification unavailable", nil)
}

func inaccessible() error {
	return apperror.NewBadRequest("model unavailable for this credential or pipeline stage")
}

// Only fixed provider endpoints receive secrets. Never surface upstream bodies,
// headers, URLs or transport errors in API responses or logs.
func (v verifier) get(ctx context.Context, endpoint, header, key string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return unavailable()
	}
	req.Header.Set(header, key)
	res, err := v.client.Do(req)
	if err != nil {
		return unavailable()
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return errRejectedCredential
	case http.StatusBadRequest:
		// Gemini reports invalid API keys with HTTP 400.
		if req.URL.Host == "generativelanguage.googleapis.com" {
			var body struct {
				Error struct{ Details []struct{ Reason string } }
			}
			if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body) == nil {
				for _, detail := range body.Error.Details {
					if detail.Reason == "API_KEY_INVALID" {
						return errRejectedCredential
					}
				}
			}
		}
		return inaccessible()
	case http.StatusNotFound:
		return inaccessible()
	case http.StatusOK:
		data, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
		if err != nil || len(data) > 2<<20 || json.Unmarshal(data, dst) != nil {
			return unavailable()
		}
		return nil
	default:
		return unavailable()
	}
}

func (v verifier) verify(ctx context.Context, provider, key string, models []model) error {
	for _, m := range models {
		if !supports(provider, m.Role) || strings.TrimSpace(m.Model) == "" ||
			strings.ContainsAny(m.Model, "/?#") ||
			m.Model == "." ||
			m.Model == ".." {
			return inaccessible()
		}
	}
	switch provider {
	case "openai":
		var list struct{ Data []struct{ ID string } }
		if err := v.get(ctx, "https://api.openai.com/v1/models", "Authorization", "Bearer "+key, &list); err != nil {
			return err
		}
		if list.Data == nil {
			return unavailable()
		}
		for _, m := range models {
			found := false
			for _, item := range list.Data {
				if item.ID == m.Model && openAIStage(m) {
					found = true
					break
				}
			}
			if !found {
				return inaccessible()
			}
		}
	case "gemini":
		const base = "https://generativelanguage.googleapis.com/v1beta/models"
		if len(models) == 0 {
			var list struct{ Models []json.RawMessage }
			if err := v.get(ctx, base+"?pageSize=1", "x-goog-api-key", key, &list); err != nil {
				return err
			}
			if list.Models == nil {
				return unavailable()
			}
		}
		for _, m := range models {
			var item struct {
				Name                       string
				SupportedGenerationMethods []string
			}
			if err := v.get(ctx, base+"/"+url.PathEscape(m.Model), "x-goog-api-key", key, &item); err != nil {
				return err
			}
			if item.Name != "models/"+m.Model ||
				!slices.Contains(item.SupportedGenerationMethods, "generateContent") {
				return inaccessible()
			}
		}
	case "deepgram":
		return v.deepgram(ctx, key, models)
	case "assemblyai":
		var token struct{ Token string }
		if err := v.get(ctx, "https://streaming.assemblyai.com/v3/token?expires_in_seconds=60", "Authorization", key, &token); err != nil {
			return err
		}
		if token.Token == "" {
			return unavailable()
		}
		for _, m := range models {
			if err := checkStreamingModel(ctx, key, m.Model); err != nil {
				return err
			}
		}
	default:
		return apperror.NewBadRequest("unsupported provider")
	}
	return nil
}

// OpenAI lists models from several incompatible APIs in one catalog.
func openAIStage(m model) bool {
	name := strings.TrimPrefix(m.Model, "ft:")
	if m.Role == "tts" {
		return strings.HasPrefix(name, "tts-") || strings.HasPrefix(name, "gpt-4o-mini-tts")
	}
	for _, excluded := range []string{"tts", "audio", "realtime", "transcribe", "image"} {
		if strings.Contains(name, excluded) {
			return false
		}
	}
	return strings.HasPrefix(name, "gpt-") || strings.HasPrefix(name, "o1") ||
		strings.HasPrefix(name, "o3") ||
		strings.HasPrefix(name, "o4")
}

type deepgramModel struct {
	Name      string
	Canonical string `json:"canonical_name"`
	Streaming bool
}

func (v verifier) deepgram(ctx context.Context, key string, models []model) error {
	const base = "https://api.deepgram.com/v1/projects"
	var list struct {
		Projects []struct {
			ID uuid.UUID `json:"project_id"`
		}
	}
	if err := v.get(ctx, base, "Authorization", "Token "+key, &list); err != nil {
		return err
	}
	if len(list.Projects) == 0 {
		return apperror.NewBadRequest("no accessible Deepgram project")
	}
	for _, project := range list.Projects {
		if project.ID == uuid.Nil {
			return unavailable()
		}
		if len(models) == 0 {
			return nil
		}
		var catalog struct{ STT, TTS []deepgramModel }
		if err := v.get(ctx, base+"/"+project.ID.String()+"/models", "Authorization", "Token "+key, &catalog); err != nil {
			return err
		}
		available := true
		for _, m := range models {
			items := catalog.STT
			if m.Role == "tts" {
				items = catalog.TTS
			}
			if !slices.ContainsFunc(items, func(item deepgramModel) bool {
				return (m.Role == "tts" || item.Streaming) &&
					(item.Name == m.Model || item.Canonical == m.Model)
			}) {
				available = false
				break
			}
		}
		if available {
			return nil
		}
	}
	return inaccessible()
}

// AssemblyAI has no per-key model catalog. Wait for Begin, then terminate
// immediately without sending audio.
func checkStreamingModel(ctx context.Context, key, name string) error {
	query := url.Values{
		"sample_rate":  {"16000"},
		"format_turns": {"true"},
		"speech_model": {name},
	}
	endpoint := "wss://streaming.assemblyai.com/v3/ws?" + query.Encode()
	config, err := websocket.NewConfig(endpoint, "https://streaming.assemblyai.com")
	if err != nil {
		return unavailable()
	}
	config.Header.Set("Authorization", key)
	return probeStream(ctx, config)
}

func probeStream(ctx context.Context, config *websocket.Config) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := config.DialContext(ctx)
	if err != nil {
		return unavailable()
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return unavailable()
	}
	conn.MaxPayloadBytes = 64 << 10
	var event struct {
		Type string
		ID   string
	}
	if err := websocket.JSON.Receive(conn, &event); err != nil {
		return unavailable()
	}
	if event.Type != "Begin" || event.ID == "" {
		return inaccessible()
	}
	if err := websocket.Message.Send(conn, `{"type":"Terminate"}`); err != nil {
		return unavailable()
	}
	return nil
}

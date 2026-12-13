package providers

// ModelReference identifies a customer-selected model without embedding secrets.
type ModelReference struct {
	verifiedCiphertext string
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	CredentialID       string `json:"credential_id,omitempty"`
	CredentialRef      string `json:"credential_ref,omitempty"` // Legacy mounted secret only.
}

type ModelConfiguration struct {
	STT ModelReference `json:"stt"`
	LLM ModelReference `json:"llm"`
	TTS ModelReference `json:"tts"`
}

type CredentialRequest struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Key      string `json:"api_key"`
}

type RotationRequest struct {
	Key string `json:"api_key"`
}

type Provider struct {
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
}

// Keep the catalog aligned with runtime/agent.py's streaming registry.
var catalog = []Provider{
	{Name: "assemblyai", Roles: []string{"stt"}},
	{Name: "deepgram", Roles: []string{"stt", "tts"}},
	{Name: "gemini", Roles: []string{"llm"}},
	{Name: "openai", Roles: []string{"llm", "tts"}},
}

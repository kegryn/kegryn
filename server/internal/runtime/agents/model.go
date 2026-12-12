package agents

// ModelReference identifies a customer-selected model without embedding secrets.
type ModelReference struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	CredentialID  string `json:"credential_id,omitempty"`
	CredentialRef string `json:"credential_ref,omitempty"` // Legacy mounted secret only.
}

type ModelConfiguration struct {
	STT ModelReference `json:"stt"`
	LLM ModelReference `json:"llm"`
	TTS ModelReference `json:"tts"`
}

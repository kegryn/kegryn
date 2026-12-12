package agents

// ModelReference identifies a customer-selected model without embedding secrets.
type ModelReference struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	CredentialRef string `json:"credential_ref"`
}

type ModelConfiguration struct {
	STT ModelReference `json:"stt"`
	LLM ModelReference `json:"llm"`
	TTS ModelReference `json:"tts"`
}

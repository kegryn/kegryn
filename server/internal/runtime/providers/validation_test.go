package providers

import "testing"

func TestStreamingRoles(t *testing.T) {
	models := ModelConfiguration{
		STT: ModelReference{Provider: "assemblyai"},
		LLM: ModelReference{Provider: "gemini"},
		TTS: ModelReference{Provider: "deepgram"},
	}
	if !models.Supported() {
		t.Fatal("rejected supported pipeline")
	}
	models.TTS.Provider = "assemblyai"
	if models.Supported() {
		t.Fatal("accepted an STT-only provider for synthesis")
	}
	if supports("openai", "realtime") {
		t.Fatal("unexpected realtime role")
	}
}

func TestValidateCredential(t *testing.T) {
	for _, req := range []CredentialRequest{
		{Name: "test", Provider: "unknown", Key: "secret"},
		{Name: "test", Provider: "openai", Key: " "},
		{Name: "test", Provider: "openai", Key: "key\nextra"},
		{Name: "", Provider: "deepgram", Key: "secret"},
	} {
		if validateCredential(req) == nil {
			t.Fatal("accepted invalid credential")
		}
	}
}

func TestModelReferencesRejectInlineSecrets(t *testing.T) {
	_, err := DecodeModelConfiguration([]byte(`{
 "stt":{"provider":"deepgram","model":"nova","credential_ref":"stt","api_key":"secret"},
 "llm":{"provider":"openai","model":"test","credential_ref":"llm"},
 "tts":{"provider":"openai","model":"test","credential_ref":"tts"}
 }`))
	if err == nil {
		t.Fatal("accepted inline secret")
	}
}

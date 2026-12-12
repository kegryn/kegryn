package agents

import (
	"encoding/json"
	"testing"
)

func TestDirectAgentSave(t *testing.T) {
	name, prompt := "Support", "Answer calls"
	req := SaveRequest{Name: &name, Instructions: &prompt}
	if _, err := validateSave(&req, true); err == nil {
		t.Fatal("agent creation requires a complete pipeline")
	}
	req.Models = json.RawMessage(`{
 "stt":{"provider":"deepgram","model":"nova","credential_id":"e80f1855-7009-4daf-92a7-f38e5cb5996a"},
 "llm":{"provider":"openai","model":"mini","credential_id":"70221662-f1a3-4e17-8601-8f44299054f9"},
 "tts":{"provider":"openai","model":"tts","credential_id":"70221662-f1a3-4e17-8601-8f44299054f9"}
 }`)
	if _, err := validateSave(&req, true); err != nil {
		t.Fatal(err)
	}
	models, err := validateSave(&SaveRequest{Instructions: &prompt}, false)
	if err != nil || models != nil {
		t.Fatal("editing instructions should preserve the existing provider bindings")
	}
}

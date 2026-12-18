package email

import (
	"strings"
	"testing"
	"time"
)

func TestTemplateCatalog(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	end := now.Add(time.Hour)
	amount, limit := int64(4_720_001), int64(5_000_000)
	const link = "https://console.kegryn.com/"
	data := Data{
		ExpiresAt: end, DetectedAt: &now, DeletedAt: &now, DisabledAt: &now, GraceEndsAt: &end,
		Organization: "Acme <script>", Name: "Alex", Role: "Admin", Inviter: "Sam", Device: "Firefox",
		Event: "Sign-in", Runtime: "Worker", Storage: "Archive", EndpointName: "Events", Reason: "Timeout",
		AmountMicros: &amount, LimitMicros: &limit, Plan: "Growth", Source: "Top-up", Period: "Daily",
		ConsoleURL: link, SecurityURL: link, AcceptURL: link, RuntimeURL: link, StorageURL: link, WebhookURL: link,
	}
	r := NewRenderer()
	files, err := templates.ReadDir("templates")
	if err != nil || len(files) != 2*len(subjects) {
		t.Fatalf("template catalog mismatch: %d files, %v", len(files), err)
	}
	for name := range subjects {
		t.Run(name, func(t *testing.T) {
			var body Body
			var err error
			switch name {
			case TemplateVerifyEmail, TemplateLoginCode, TemplateRecoveryCode:
				if _, err := r.Render(name, data); err == nil {
					t.Fatal("OTP accepted by delivery queue")
				}
				body, err = r.VerificationCode(name, "012345")
				if !strings.Contains(body.HTML, ">012345<") || !strings.Contains(body.Text, "012345") || strings.Contains(body.Subject, "012345") {
					t.Fatal("invalid code placement")
				}
			default:
				body, err = r.Render(name, data)
			}
			if err != nil {
				t.Fatal(err)
			}
			if !requiredText(body.Subject) || strings.Contains(body.HTML, "<script>") {
				t.Fatal("invalid subject or unescaped markup")
			}
			for _, content := range []string{body.HTML, body.Text} {
				if content == "" || strings.Contains(content, "{{") || strings.Contains(content, "KEGRYNFIELD") || strings.Contains(content, "<no value>") {
					t.Fatal("incomplete message")
				}
				if name == TemplateSpendingWarning && (!strings.Contains(content, "$4.720001") || !strings.Contains(content, "$5.00")) {
					t.Fatal("lost microdollar precision")
				}
			}
		})
	}
}

func TestTemplateValidation(t *testing.T) {
	r := NewRenderer()
	now := time.Now()
	data := Data{ExpiresAt: now.Add(time.Hour), DetectedAt: &now, Organization: "Acme", ConsoleURL: "javascript:alert(1)"}
	if _, err := r.Render(TemplateWelcome, data); err == nil {
		t.Fatal("unsafe link accepted")
	}
	data.ConsoleURL = "https://console.kegryn.com/"
	if _, err := r.Render(TemplateLowBalance, data); err == nil {
		t.Fatal("missing balance accepted")
	}
	if _, err := r.VerificationCode(TemplateLoginCode, "12a456"); err == nil {
		t.Fatal("malformed code accepted")
	}
	if _, err := r.VerificationCode(TemplateWelcome, "012345"); err == nil {
		t.Fatal("unsupported challenge accepted")
	}
}

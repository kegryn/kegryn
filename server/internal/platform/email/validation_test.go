package email

import (
	"strings"
	"testing"
	"time"
)

func TestGeneratedTemplates(t *testing.T) {
	eventTime := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	const label = "Example <script>&"
	const link = "https://example.com/review?a=1&b=2"
	data := Data{
		ExpiresAt:    eventTime.Add(time.Hour),
		Organization: label, Inviter: label, Role: "member", AcceptURL: link,
		Name: label, DeletedAt: &eventTime,
		Runtime: label, RuntimeURL: link, DetectedAt: &eventTime,
		Event: label, SecurityURL: link, Storage: label, StorageURL: link,
		EndpointName: label, DisabledAt: &eventTime, Reason: label, WebhookURL: link,
	}
	for _, name := range []string{
		TemplateAccountDeletion, TemplateOrganizationInvitation,
		TemplateRuntimeUnavailable, TemplateSecurityAlert,
		TemplateStorageUnavailable, TemplateWebhookDisabled,
	} {
		t.Run(name, func(t *testing.T) {
			message, err := NewRenderer().Render(name, data)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(message.HTML, "&lt;script&gt;&amp;") ||
				strings.Contains(message.HTML, "<script>") ||
				!strings.Contains(message.Text, label) {
				t.Fatal("incorrect contextual escaping")
			}
			if name != TemplateAccountDeletion &&
				(!strings.Contains(message.HTML, "a=1&amp;b=2") || !strings.Contains(message.Text, link)) {
				t.Fatal("incorrect action URL rendering")
			}
			for _, value := range []string{message.Subject, message.HTML, message.Text} {
				if strings.Contains(value, "KEGRYNFIELD") || strings.Contains(value, "#ZgotmplZ") {
					t.Fatal("unresolved or unsafe template value")
				}
			}
		})
	}
}

func TestNotificationValidation(t *testing.T) {
	for _, value := range []string{"javascript:alert(1)", "http://example.com", "//example.com", "https://user@example.com", "https://example.com/\\evil", "https://example.com/\n"} {
		if ValidURL(value) {
			t.Errorf("accepted invalid URL %q", value)
		}
	}
	for _, value := range []string{"https://example.com", "http://localhost:3000", "http://127.0.0.1:3000"} {
		if !ValidURL(value) {
			t.Errorf("rejected valid URL %q", value)
		}
	}
	if requiredText("hello\r\nBcc: test@example.com") || requiredText(" ") {
		t.Fatal("accepted invalid text")
	}
}

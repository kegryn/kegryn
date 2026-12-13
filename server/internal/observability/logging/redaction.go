package logging

import (
	"log/slog"
	"strings"
)

var normalizeKey = strings.NewReplacer("-", "", "_", "", ".", "")

// Filter structured attributes, including attributes bound with Logger.With.
// Keep messages static and never pass raw request bodies or arbitrary payloads.
func redact(groups []string, a slog.Attr) slog.Attr {
	for _, group := range groups {
		if sensitive(group) {
			return slog.Attr{}
		}
	}
	if sensitive(a.Key) {
		return slog.String(a.Key, "[REDACTED]")
	}
	return a
}

func sensitive(key string) bool {
	key = normalizeKey.Replace(strings.ToLower(key))
	for _, suffix := range []string{
		"authorization", "cookie", "token", "secret", "password", "apikey",
		"privatekey", "reloopkey", "encryptionkey", "credential", "credentials",
		"email", "phone", "phonenumber", "transcript", "audio", "arguments",
		"payload", "body", "url", "query", "dsn", "magiclink",
	} {
		if strings.HasSuffix(key, suffix) {
			return true
		}
	}
	return false
}

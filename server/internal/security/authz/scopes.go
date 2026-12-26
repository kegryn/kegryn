package authz

// Scope limits the capabilities exposed by a credential.
type Scope string

const (
	ScopeOrganizationRead Scope = "organization:read"
	ScopeMembersRead      Scope = "members:read"
	ScopeMembersWrite     Scope = "members:write"
	// Credential lifecycle writes intentionally have no token scope. Creating,
	// updating, and revoking organization tokens requires an owner/admin session
	// so a compromised token cannot mint a more privileged replacement.
	ScopeCredentialsRead  Scope = "credentials:read"
	ScopeVoiceAgentsRead  Scope = "voice-agents:read"
	ScopeVoiceAgentsWrite Scope = "voice-agents:write"
	ScopeCallsRead        Scope = "calls:read"
	ScopeCallsWrite       Scope = "calls:write"
	ScopeRecordingsRead   Scope = "recordings:read"
	ScopeRecordingsWrite  Scope = "recordings:write"
	ScopeKnowledgeRead    Scope = "knowledge:read"
	ScopeKnowledgeWrite   Scope = "knowledge:write"
	ScopeStorageRead      Scope = "storage:read"
	ScopeStorageWrite     Scope = "storage:write"
	ScopeNumbersRead      Scope = "numbers:read"
	ScopeNumbersWrite     Scope = "numbers:write"
	ScopeCarriersRead     Scope = "carriers:read"
	ScopeCarriersWrite    Scope = "carriers:write"
	ScopeTrunksRead       Scope = "trunks:read"
	ScopeTrunksWrite      Scope = "trunks:write"
	ScopeWebhooksRead     Scope = "webhooks:read"
	ScopeWebhooksWrite    Scope = "webhooks:write"
	ScopeAuditRead        Scope = "audit:read"
	ScopeAuditWrite       Scope = "audit:write"
	ScopeWebRTCRead       Scope = "webrtc:read"
	ScopeWebRTCWrite      Scope = "webrtc:write"
	ScopeNetworkingRead   Scope = "networking:read"
	ScopeNetworkingWrite  Scope = "networking:write"
	ScopeRetentionRead    Scope = "retention:read"
	ScopeRetentionWrite   Scope = "retention:write"
	ScopeCommercialRead   Scope = "commercial:read"
)

func (s Scope) IsValid() bool {
	switch s {
	case ScopeOrganizationRead,
		ScopeMembersRead,
		ScopeMembersWrite,
		ScopeCredentialsRead,
		ScopeVoiceAgentsRead, ScopeVoiceAgentsWrite,
		ScopeCallsRead, ScopeCallsWrite,
		ScopeRecordingsRead, ScopeRecordingsWrite,
		ScopeStorageRead, ScopeStorageWrite,
		ScopeKnowledgeRead, ScopeKnowledgeWrite,
		ScopeNumbersRead, ScopeNumbersWrite,
		ScopeCarriersRead, ScopeCarriersWrite,
		ScopeTrunksRead, ScopeTrunksWrite,
		ScopeWebhooksRead, ScopeWebhooksWrite,
		ScopeAuditRead, ScopeAuditWrite,
		ScopeWebRTCRead, ScopeWebRTCWrite,
		ScopeNetworkingRead, ScopeNetworkingWrite,
		ScopeRetentionRead, ScopeRetentionWrite,
		ScopeCommercialRead:
		return true
	default:
		return false
	}
}

package httpapi

// Developer-facing operation metadata is shared by the generated API contracts.
var developerOperationMetadata = map[string]struct {
	Summary     string
	Description string
}{
	"listAgents": {"List agents", "Retrieve configured agents."},
	"createAgent": {
		"Create agent",
		"Create an agent with instructions and model configuration.",
	},
	"getAgent":       {"Get agent", "Retrieve an agent by ID."},
	"updateAgent":    {"Update agent", "Update an existing agent configuration."},
	"archiveAgent":   {"Archive agent", "Archive an agent."},
	"listAgentTools": {"List agent tools", "Retrieve tool permissions for an agent."},
	"setAgentTool":   {"Set agent tool permission", "Enable or disable a supported agent tool."},
	"listAuditEvents": {
		"List audit events",
		"Retrieve customer audit events using supported filters.",
	},
	"listCalls": {"List calls", "Retrieve call records using supported filters."},
	"createCall": {
		"Create outbound call",
		"Request an outbound call through a configured trunk.",
	},
	"getCall":             {"Get call", "Retrieve a call by ID."},
	"hangupCall":          {"Hang up call", "Request termination of a call."},
	"listNetworkPolicies": {"List network policies", "Retrieve configured API network policies."},
	"createNetworkPolicy": {"Create network policy", "Create an API network access rule."},
	"deleteNetworkPolicy": {"Delete network policy", "Remove an API network access rule."},
	"updateNetworkPolicy": {"Update network policy", "Update an API network access rule."},
	"listNumbers":         {"List phone numbers", "Retrieve registered phone numbers."},
	"createNumber": {
		"Register phone number",
		"Register a phone number for use with your integration.",
	},
	"deleteNumber":      {"Delete phone number", "Remove a registered phone number."},
	"getNumber":         {"Get phone number", "Retrieve a registered phone number by ID."},
	"updateNumber":      {"Update phone number", "Update a registered phone number."},
	"removeNumberAgent": {"Remove number agent", "Remove the agent association from a phone number."},
	"getNumberAgent":    {"Get number agent", "Retrieve the agent association for a phone number."},
	"setNumberAgent":    {"Set number agent", "Associate an agent with a phone number."},
	"setNumberTrunk":    {"Set number trunk", "Update the trunk association for a phone number."},
	"listProviders":     {"List providers", "Retrieve supported model providers."},
	"listRecordings":    {"List recordings", "Retrieve recording metadata."},
	"deleteRecording":   {"Delete recording", "Request deletion of a recording."},
	"getRecording":      {"Get recording", "Retrieve recording metadata by ID."},
	"getPlayback": {
		"Get recording playback",
		"Retrieve the authenticated playback URL for a completed recording.",
	},
	"streamRecording":       {"Stream recording", "Retrieve audio content for a completed recording."},
	"listRetentionPolicies": {"List retention policies", "Retrieve configured data retention policies."},
	"deleteRetentionPolicy": {"Delete retention policy", "Remove the retention policy for a resource."},
	"setRetentionPolicy":    {"Set retention policy", "Configure retention for a supported resource."},
	"getRuntimeSession":     {"Get runtime session", "Retrieve a runtime session by ID."},
	"stopRuntimeSession": {
		"Stop runtime session",
		"Request a stop using the current session generation.",
	},
	"listStorageIntegrations": {"List storage integrations", "Retrieve configured storage integrations."},
	"createStorageIntegration": {
		"Create storage integration",
		"Configure an S3-compatible storage destination.",
	},
	"getStorageIntegration": {"Get storage integration", "Retrieve a storage integration by ID."},
	"rotateStorageCredentials": {
		"Rotate storage credentials",
		"Replace credentials for a storage integration.",
	},
	"setRecordingPolicy": {
		"Set recording policy",
		"Configure whether a storage integration records calls.",
	},
	"testStorageIntegration": {
		"Test storage integration",
		"Verify access to a configured storage destination.",
	},
	"listTrunks":     {"List SIP trunks", "Retrieve configured SIP trunks."},
	"createTrunk":    {"Create SIP trunk", "Configure a SIP trunk."},
	"deleteTrunk":    {"Delete SIP trunk", "Remove a SIP trunk."},
	"getTrunk":       {"Get SIP trunk", "Retrieve a SIP trunk by ID."},
	"updateTrunk":    {"Update SIP trunk", "Update a SIP trunk configuration."},
	"listEndpoints":  {"List trunk endpoints", "Retrieve endpoints configured for a SIP trunk."},
	"createEndpoint": {"Create trunk endpoint", "Add an endpoint to a SIP trunk."},
	"deleteEndpoint": {"Delete trunk endpoint", "Remove an endpoint from a SIP trunk."},
	"getEndpoint":    {"Get trunk endpoint", "Retrieve a trunk endpoint by ID."},
	"updateEndpoint": {"Update trunk endpoint", "Update a trunk endpoint configuration."},
	"setInboundAuth": {
		"Set inbound authentication",
		"Configure authentication for inbound SIP traffic.",
	},
	"clearOutboundAuth": {
		"Clear outbound authentication",
		"Remove outbound SIP authentication credentials.",
	},
	"setOutboundAuth": {
		"Set outbound authentication",
		"Configure authentication for outbound SIP traffic.",
	},
	"listSourceIPs": {
		"List source IP ranges",
		"Retrieve configured inbound SIP source IP ranges.",
	},
	"createSourceIP": {"Add source IP range", "Add an inbound SIP source IP range to a trunk."},
	"deleteSourceIP": {
		"Delete source IP range",
		"Remove an inbound SIP source IP range from a trunk.",
	},
	"validateTrunk": {"Validate SIP trunk", "Validate a configured SIP trunk."},
	"listWebhooks":  {"List webhooks", "Retrieve configured webhook endpoints."},
	"createWebhook": {"Create webhook", "Register an HTTPS endpoint and event subscriptions."},
	"deleteWebhook": {"Delete webhook", "Remove a webhook endpoint from active delivery."},
	"getWebhook":    {"Get webhook", "Retrieve a webhook endpoint by ID."},
	"updateWebhook": {"Update webhook", "Update webhook endpoint settings."},
	"listWebhookDeliveries": {
		"List webhook deliveries",
		"Retrieve delivery records for a webhook endpoint.",
	},
	"getWebhookDelivery":   {"Get webhook delivery", "Retrieve a webhook delivery record by ID."},
	"retryWebhookDelivery": {"Retry webhook delivery", "Request another attempt for a failed delivery."},
	"rotateWebhookSecret": {
		"Rotate webhook signing secret",
		"Replace the signing secret for a webhook endpoint.",
	},
	"testWebhook": {"Test webhook", "Send a signed test event to a webhook endpoint."},
	"issueICECredentials": {
		"Issue ICE credentials",
		"Retrieve temporary ICE credentials for WebRTC connectivity.",
	},
}

export const keys = {
  session: ["session"] as const,
  flow: ["flow"] as const,
  organizations: (sessionId: string) =>
    ["private", sessionId, "organizations"] as const,
  organization: (sessionId: string, organizationId: string) =>
    ["private", sessionId, "organization", organizationId] as const,
  billing: (sessionId: string, organizationId: string) =>
    [...keys.organization(sessionId, organizationId), "billing"] as const,
  agents: (sessionId: string, organizationId: string) =>
    [...keys.organization(sessionId, organizationId), "agents"] as const,
  telephony: (sessionId: string, organizationId: string) =>
    [...keys.organization(sessionId, organizationId), "telephony"] as const,
  media: (sessionId: string, organizationId: string) =>
    [...keys.organization(sessionId, organizationId), "media"] as const,
  platform: (sessionId: string, organizationId: string) =>
    [...keys.organization(sessionId, organizationId), "platform"] as const,
};

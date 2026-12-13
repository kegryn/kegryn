import { compile } from "./compiler";
import {
  AccountDeletion,
  OrganizationInvitation,
  RuntimeUnavailable,
  SecurityAlert,
  StorageUnavailable,
  WebhookDisabled,
} from "./index";

// Only worker emails need Go field bindings.
export const templates = {
  "account-deletion": compile(AccountDeletion, {
    name: "Name",
    deletedAt: "DeletedAt",
  }),
  "organization-invitation": compile(OrganizationInvitation, {
    organization: "Organization",
    inviter: "Inviter",
    role: "Role",
    acceptUrl: "AcceptURL",
    expiry: "Expiry",
  }),
  "runtime-unavailable": compile(RuntimeUnavailable, {
    organization: "Organization",
    runtime: "Runtime",
    detectedAt: "DetectedAt",
    runtimeUrl: "RuntimeURL",
  }),
  "security-alert": compile(SecurityAlert, {
    organization: "Organization",
    event: "Event",
    detectedAt: "DetectedAt",
    securityUrl: "SecurityURL",
  }),
  "storage-unavailable": compile(StorageUnavailable, {
    organization: "Organization",
    storage: "Storage",
    detectedAt: "DetectedAt",
    storageUrl: "StorageURL",
  }),
  "webhook-disabled": compile(WebhookDisabled, {
    organization: "Organization",
    endpointName: "EndpointName",
    disabledAt: "DisabledAt",
    reason: "Reason",
    webhookUrl: "WebhookURL",
  }),
};

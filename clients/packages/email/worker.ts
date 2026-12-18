import { compile } from "./compiler";
import {
  AccountDeletion,
  AccountDisabled,
  EmailChanged,
  InvitationAccepted,
  LoginCode,
  MemberRemoved,
  NewSignIn,
  OrganizationDeleted,
  OrganizationInvitation,
  OwnershipTransferred,
  PasswordChanged,
  PasswordCreated,
  PasswordReset,
  PaymentFailed,
  RechargeFailed,
  RechargeSuspended,
  RecoveryCode,
  RoleChanged,
  RuntimeUnavailable,
  SecurityAlert,
  StorageUnavailable,
  VerifyEmail,
  WebhookDisabled,
} from "./index";

// Map React props to fields supplied by the Go renderer.
export const templates = {
  "verify-email": compile(VerifyEmail, { code: "Code" }),
  "login-code": compile(LoginCode, { code: "Code" }),
  "recovery-code": compile(RecoveryCode, { code: "Code" }),
  "new-sign-in": compile(NewSignIn, {
    device: "Device",
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "password-created": compile(PasswordCreated, {
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "password-changed": compile(PasswordChanged, {
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "password-reset": compile(PasswordReset, {
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "email-changed": compile(EmailChanged, {
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "account-disabled": compile(AccountDisabled, { detectedAt: "DetectedAt" }),
  "invitation-accepted": compile(InvitationAccepted, {
    organization: "Organization",
    name: "Name",
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "member-removed": compile(MemberRemoved, {
    organization: "Organization",
    detectedAt: "DetectedAt",
  }),
  "role-changed": compile(RoleChanged, {
    organization: "Organization",
    role: "Role",
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "ownership-transferred": compile(OwnershipTransferred, {
    organization: "Organization",
    name: "Name",
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "organization-deleted": compile(OrganizationDeleted, {
    organization: "Organization",
    detectedAt: "DetectedAt",
  }),
  "recharge-failed": compile(RechargeFailed, {
    organization: "Organization",
    amount: "Amount",
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "recharge-suspended": compile(RechargeSuspended, {
    organization: "Organization",
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),
  "payment-failed": compile(PaymentFailed, {
    organization: "Organization",
    detectedAt: "DetectedAt",
    consoleUrl: "ConsoleURL",
  }),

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

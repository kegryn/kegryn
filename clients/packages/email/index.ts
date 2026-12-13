export { render } from "react-email";
export type { AccountDeletionProps } from "./emails/account-deletion";
export { default as AccountDeletion } from "./emails/account-deletion";
export {
  default as MagicLink,
  type MagicLinkProps,
  renderMagicLink,
} from "./emails/console/magic-link";
export type { OrganizationInvitationProps } from "./emails/organization-invitation";
export { default as OrganizationInvitation } from "./emails/organization-invitation";
export type { RuntimeUnavailableProps } from "./emails/runtime-unavailable";
export { default as RuntimeUnavailable } from "./emails/runtime-unavailable";
export type { SecurityAlertProps } from "./emails/security-alert";
export { default as SecurityAlert } from "./emails/security-alert";
export type { StorageUnavailableProps } from "./emails/storage-unavailable";
export { default as StorageUnavailable } from "./emails/storage-unavailable";
export type { WebhookDisabledProps } from "./emails/webhook-disabled";
export { default as WebhookDisabled } from "./emails/webhook-disabled";

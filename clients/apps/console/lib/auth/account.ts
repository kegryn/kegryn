import type { components } from "@kegryn/api";
import { z } from "zod";
import { contract } from "@/lib/api/client";

type Schemas = components["schemas"];
const timestamp = z.iso.datetime({ offset: true });
const profile = z.object({
  id: z.uuid(),
  email: z.string(),
  name: z.string().nullable(),
  email_verified_at: timestamp.nullable(),
  disabled_at: timestamp.nullable(),
  deleted_at: timestamp.nullable(),
  auth_valid_after: timestamp.nullable(),
  created_at: timestamp,
  updated_at: timestamp,
}) satisfies z.ZodType<Schemas["UserProfile"]>;

const methods = z.object({
  password: z.boolean(),
  email_otp: z.boolean(),
}) satisfies z.ZodType<Schemas["Methods"]>;

export function currentUser(signal?: AbortSignal) {
  return contract(
    profile,
    (api, options) => api.GET("/v1/users/me", options),
    signal,
  );
}

export function updateProfile(body: Schemas["ProfileInput"]) {
  return contract(profile, (api, options) =>
    api.PATCH("/v1/users/me", { ...options, body }),
  );
}

export function deleteAccount() {
  return contract(z.undefined(), (api, options) =>
    api.DELETE("/v1/users/me", options),
  );
}

export function changeEmail(body: Schemas["EmailInput"]) {
  return contract(z.undefined(), (api, options) =>
    api.POST("/v1/users/email", { ...options, body }),
  );
}

export function resendEmailChange() {
  return contract(z.undefined(), (api, options) =>
    api.POST("/v1/users/email/resend", options),
  );
}

export function verifyEmailChange(body: Schemas["VerificationInput"]) {
  return contract(z.undefined(), (api, options) =>
    api.POST("/v1/users/email/verify", { ...options, body }),
  );
}

export function listCredentials(signal?: AbortSignal) {
  return contract(
    methods,
    (api, options) => api.GET("/v1/users/credentials", options),
    signal,
  );
}

export function createPassword(body: Schemas["CreatePassword"]) {
  return contract(z.undefined(), (api, options) =>
    api.POST("/v1/users/credentials/password", { ...options, body }),
  );
}

export function replacePassword(body: Schemas["PasswordInput"]) {
  return contract(z.undefined(), (api, options) =>
    api.PUT("/v1/users/credentials/password", { ...options, body }),
  );
}

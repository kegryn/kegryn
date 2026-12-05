import { createEnv } from "@t3-oss/env-nextjs";
import * as z from "zod";

const backendURL = z.url().refine((value) => {
  try {
    const url = new URL(value);

    return (
      (url.protocol === "http:" || url.protocol === "https:") &&
      !url.username &&
      !url.password &&
      !url.search &&
      !url.hash &&
      (url.pathname === "/" || url.pathname === "")
    );
  } catch {
    return false;
  }
}, "BACKEND_URL must be an HTTP(S) origin without credentials, path, query, or fragment.");

export const env = createEnv({
  server: {
    BETTER_AUTH_SECRET: z.string().min(32),
    BETTER_AUTH_URL: z.url(),
    DATABASE_URL: z.url(),
    RELOOP_KEY: z.string().min(1),
    RELOOP_FROM: z.string().min(1),
    BACKEND_URL: backendURL.optional(),
    BFF_IDENTITY_ISSUER: z.url().optional(),
    BFF_IDENTITY_AUDIENCE: z.string().min(1).optional(),
    BFF_IDENTITY_PRIVATE_KEY: z.string().min(1).optional(),
    BFF_IDENTITY_KEY_ID: z.string().min(1).optional(),
    GOOGLE_CLIENT_ID: z.string().min(1).optional(),
    GOOGLE_CLIENT_SECRET: z.string().min(1).optional(),
    GITHUB_CLIENT_ID: z.string().min(1).optional(),
    GITHUB_CLIENT_SECRET: z.string().min(1).optional()
  },
  client: {},
  experimental__runtimeEnv: {}
});

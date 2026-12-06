import { createEnv } from "@t3-oss/env-nextjs";
import * as z from "zod";

const httpURL = z.url().refine((value) => {
  const protocol = new URL(value).protocol;
  return protocol === "http:" || protocol === "https:";
}, "Must be an HTTP or HTTPS URL");

const backendURL = httpURL.refine((value) => {
  const url = new URL(value);

  return (
    url.pathname === "/" &&
    !url.username &&
    !url.password &&
    !url.search &&
    !url.hash &&
    (process.env.NODE_ENV !== "production" || url.protocol === "https:")
  );
}, "Must be an origin without credentials, path, query, or fragment, and use HTTPS in production");

export const env = createEnv({
  server: {
    BETTER_AUTH_SECRET: z.string().min(32),
    BETTER_AUTH_URL: httpURL,
    DATABASE_URL: z.url(),
    RELOOP_KEY: z.string().min(1),
    RELOOP_FROM: z.string().min(1),
    BACKEND_URL: backendURL,
    BFF_IDENTITY_PRIVATE_KEY: z.string().min(1),
    BFF_IDENTITY_KEY_ID: z.string().min(1),
    GOOGLE_CLIENT_ID: z.string().min(1).optional(),
    GOOGLE_CLIENT_SECRET: z.string().min(1).optional(),
    GITHUB_CLIENT_ID: z.string().min(1).optional(),
    GITHUB_CLIENT_SECRET: z.string().min(1).optional()
  },
  client: {},
  experimental__runtimeEnv: {}
});

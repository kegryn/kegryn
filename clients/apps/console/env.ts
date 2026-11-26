import { createEnv } from "@t3-oss/env-nextjs";
import * as z from "zod";

export const env = createEnv({
  server: {
    BACKEND_URL: z.url(),
    CONSOLE_URL: z.url(),
    STYTCH_PROJECT_ID: z.string().min(1),
    STYTCH_PUBLIC_TOKEN: z.string().min(1),
    STYTCH_SECRET: z.string().min(1),
  },
  client: {},
});

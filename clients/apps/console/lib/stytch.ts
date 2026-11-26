import "server-only";

import { env } from "@/env";
import { Client } from "stytch";

export const stytchClient = new Client({
  project_id: env.STYTCH_PROJECT_ID,
  secret: env.STYTCH_SECRET,
});

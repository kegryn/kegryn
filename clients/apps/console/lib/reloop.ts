import "server-only";

import Reloop from "reloop-email";

import { env } from "@/env";

export const reloop = new Reloop({
  apiKey: env.RELOOP_KEY,
});

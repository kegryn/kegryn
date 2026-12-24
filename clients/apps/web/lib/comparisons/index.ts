import { bland } from "./bland";
import { livekit } from "./livekit";
import { pipecat } from "./pipecat";
import { retell } from "./retell";
import { vapi } from "./vapi";

export const comparisons = {
  vapi,
  retell,
  bland,
  livekit,
  pipecat,
};

export const sharedSections = [
  {
    title: "Zero standing agent credentials",
    body: "Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action; authorization is a separate decision.",
  },
  {
    title: "Infrastructure sovereignty",
    body: "Bring your own SIP carrier, models and S3-compatible audio storage (on paid plans). Provider ownership does not by itself guarantee data residency or regulatory compliance.",
  },
  {
    title: "Production privacy and telephony",
    body: "Kegryn lists native 8 kHz VAD and always-on PII redaction across plans. These features do not establish a latency advantage or compliance certification.",
  },
  {
    title: "Kegryn cost model",
    body: "Kegryn Core is listed at $99/month with $70 in non-rolling usage credit, $0.03 per runtime minute and $0.001 per minted token. At 10,000 minutes and 10,000 tokens, metered usage is $310 and the platform bill is $339 after credit, excluding taxes, concurrency add-ons and external carrier, model and storage costs. This is illustrative, not an equivalent all-in competitor quote.",
  },
];

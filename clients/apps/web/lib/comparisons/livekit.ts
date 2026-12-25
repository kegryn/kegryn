import type { Comparison } from "./types";

export const livekit = {
  name: "LiveKit Agents",
  category: "framework",
  description: "Real-time agent infrastructure",
  overview:
    "LiveKit offers an open-source agent framework with cloud or self-hosted deployment. Kegryn focuses on a packaged telephony runtime with built-in call-bound authorization.",
  rows: [
    {
      label: "Architecture",
      kegryn:
        "Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides.",
      competitor:
        "Open-source framework for real-time audio, video and text agents. Agents run on LiveKit Cloud or on infrastructure you operate.",
    },
    {
      label: "Telephony",
      kegryn:
        "Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs.",
      competitor:
        "SIP telephony through LiveKit Phone Numbers or third-party SIP trunks. LiveKit Cloud includes one US local number, then charges rental and per-minute inbound or SIP rates.",
    },
    {
      label: "Models and voices",
      kegryn:
        "Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider.",
      competitor:
        "LiveKit Inference or external speech, language and voice providers. Inference credits are included in each plan, and external provider costs stay separate.",
    },
    {
      label: "Pricing model",
      kegryn:
        "Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers.",
      competitor:
        "Build: $0 with 1,000 agent minutes. Ship: from $50/mo with 5,000 minutes, then $0.01/min. Scale: from $500/mo with 50,000 minutes, then $0.01/min. Enterprise: custom.",
    },
    {
      label: "Authorization",
      kegryn:
        "Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls.",
      competitor:
        "Tokens control room and participant access. Tool authorization for business actions remains application code.",
    },
    {
      label: "Data and privacy",
      kegryn:
        "Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign.",
      competitor:
        "Agent observability data is deleted 30 days after a session ends. LiveKit Inference is zero data retention on all plans by default, which covers prompts, audio and model outputs sent through Inference, not observability data. Export of session recordings, transcripts, traces and logs to cloud storage is marked Coming soon on Ship, Scale and Enterprise, and not included on Build. AWS Assume Role for S3 egress is available on Enterprise. Recording and observability are metered resources on LiveKit Cloud.",
    },
    {
      label: "Deployment",
      kegryn:
        "Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans.",
      competitor:
        "LiveKit Cloud provides managed scaling and per-second metering. Self-hosting shifts cost to compute, networking, operations and model providers.",
    },
    {
      label: "Best fit",
      kegryn:
        "Teams that need a voice agent runtime and a separate authorization layer for real-world actions.",
      competitor:
        "Code-first teams building real-time voice, video or multimodal agents that want deployment flexibility.",
    },
  ],
  sections: [
    {
      title: "Architecture",
      body: "LiveKit Agents is an open-source framework for real-time audio, video and text agents. It supports SIP telephony, self-hosted servers and managed cloud deployment. Kegryn provides a packaged telephony runtime with a separate authorization boundary for tool calls, and it keeps carrier, model and storage accounts with the customer.",
    },
    {
      title: "Telephony",
      body: "LiveKit supports SIP telephony through LiveKit Phone Numbers or third-party SIP trunks. LiveKit Cloud plans include one US local number, then charge $1/mo per additional number. US local inbound minutes have an allowance of 50 on Build, 100 on Ship and 1,000 on Scale, then $0.01/min on Ship and Scale. Third-party SIP minutes have an allowance of 1,000 on Build, 5,000 on Ship and 50,000 on Scale, then $0.004/min on Ship and $0.003/min on Scale plus carrier costs. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account.",
    },
    {
      title: "Pricing and runtime economics",
      body: "LiveKit Cloud meters agent session time in one-second increments with a 10-second minimum per session. Build is free and includes 1,000 agent session minutes, 5 concurrent sessions and 1 deployment. Ship costs from $50/mo and includes 5,000 agent session minutes, 20 concurrent sessions and 2 deployments, then $0.01/min. Scale costs from $500/mo and includes 50,000 agent session minutes, up to 600 concurrent sessions starting at 50 and 4 deployments, then $0.01/min. Enterprise is custom. LiveKit Inference credits are $2.50 on Build, $5 on Ship and $50 on Scale. Self-hosting shifts costs to compute, networking, operations and model providers. A framework license is not a complete deployment cost.",
    },
    {
      title: "Security and data ownership",
      body: "Compare room access controls, application tool authorization, recording policies and PII handling. LiveKit room tokens grant access to rooms and participants. LiveKit Cloud deletes agent observability data 30 days after a session ends. LiveKit Inference is zero data retention on all plans by default, but that covers prompts, audio and model outputs sent through Inference, not stored observability data. Export of observability artifacts to your own cloud storage is marked Coming soon on Ship, Scale and Enterprise, and not included on Build. AWS Assume Role for S3 egress is available on Enterprise. Kegryn lists call-bound identity, scoped ephemeral tokens, always-on PII redaction and customer-owned audio storage on paid plans. Room access and tool authorization solve different problems, so review both layers for any voice agent that takes real actions.",
    },
    {
      title: "Authorization and tool access",
      body: "LiveKit gives application code control over tool use. Teams implement policy checks, credential storage and audit logging in their agent code. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.",
    },
    {
      title: "Deployment trade-offs",
      body: "LiveKit suits code-first multimodal applications and teams that want deployment control across cloud and self-hosted environments. Kegryn targets teams seeking a packaged telephony runtime and identity layer with customer-owned providers. LiveKit teams own more application code and operational work. Kegryn teams own provider selection and integration for models and telephony.",
    },
  ],
  sources: [
    "https://docs.livekit.io/agents/",
    "https://docs.livekit.io/deploy/admin/billing",
    "https://docs.livekit.io/deploy/admin/quotas-and-limits/",
    "https://docs.livekit.io/testing/observability/insights",
    "https://docs.livekit.io/agents/models/inference",
    "https://livekit.com/pricing",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;

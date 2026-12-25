import type { Comparison } from "./types";

export const pipecat = {
  name: "Pipecat",
  category: "framework",
  description: "Composable agent pipelines",
  overview:
    "Pipecat offers composable open-source pipelines for voice and multimodal agents, including video, images and UI control. Kegryn focuses on a packaged telephony runtime for SIP voice and a built-in authorization boundary.",
  rows: [
    {
      label: "Architecture",
      kegryn:
        "Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides.",
      competitor:
        "Open-source Python framework for real-time voice and multimodal agents. Pipelines connect speech, language and transport services in one process or across servers.",
    },
    {
      label: "Telephony",
      kegryn:
        "Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs.",
      competitor:
        "Telephony through Twilio, Telnyx, Plivo and Exotel over WebSocket, any SIP trunk through SIPTransport, or Daily PSTN. Advanced call control needs SIP or WebRTC transport.",
    },
    {
      label: "Models and voices",
      kegryn:
        "Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider.",
      competitor:
        "Bring any speech-to-text, language model and text-to-speech provider. Pipecat includes no provider credits, so each provider is billed directly.",
    },
    {
      label: "Pricing model",
      kegryn:
        "Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers.",
      competitor:
        "The framework is free under BSD-2. Production costs include hosting, media transport, model providers, storage and engineering time. Pipecat Cloud is a separate managed option.",
    },
    {
      label: "Authorization",
      kegryn:
        "Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls.",
      competitor:
        "Tool authorization, policy evaluation and credential scope are implemented by the application team.",
    },
    {
      label: "Data and privacy",
      kegryn:
        "Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign.",
      competitor:
        "Data retention, redaction and storage are controlled by the services the team connects. Review each provider and transport in the pipeline.",
    },
    {
      label: "Deployment",
      kegryn:
        "Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans.",
      competitor:
        "Self-hosted or custom deployments require teams to operate the stack; Pipecat Cloud is a managed deployment option.",
    },
    {
      label: "Best fit",
      kegryn:
        "Teams that need a voice agent runtime and a separate authorization layer for real-world actions.",
      competitor:
        "Teams building custom voice or multimodal pipelines who want full control over pipeline logic, transports and provider choices.",
    },
  ],
  sections: [
    {
      title: "Architecture",
      body: "Pipecat is an open-source Python framework for composing AI services, network transports and audio processing. It supports voice agents and runs on your own infrastructure or on Pipecat Cloud. Kegryn provides a packaged telephony runtime with a separate authorization boundary for tool calls, and it keeps carrier, model and storage accounts with the customer.",
    },
    {
      title: "Telephony",
      body: "Pipecat connects to telephony through Twilio, Telnyx, Plivo and Exotel over WebSocket, through any SIP trunk with SIPTransport, or through Daily PSTN. WebSocket telephony offers basic call control managed by the provider and does not cover transfers or reconnects. SIP and WebRTC transports provide full call control, including transfers, forwarding and multi-party calls. Teams must deploy and scale the telephony integration and media transport. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account.",
    },
    {
      title: "Pricing and runtime economics",
      body: "The Pipecat framework is free to use under the BSD-2 license. Production costs include hosting or Pipecat Cloud, media transport, speech and language model providers, storage and operational engineering. Pipecat Cloud is a separate managed option with its own pricing. Kegryn charges $0.03 per runtime minute and $0.001 per minted token plus the monthly plan fee, which includes monthly usage credits on Core ($70) and Shield ($375). Its carrier, model and storage costs stay in customer accounts.",
    },
    {
      title: "Security and data ownership",
      body: "Application teams should evaluate tool authorization, data retention, redaction and storage in their chosen stack. Pipecat does not dictate model, storage or carrier providers, so data flows depend on the services the team connects. Kegryn lists call-bound identity, ephemeral token minting, always-on PII redaction and customer-owned audio storage on paid plans as runtime features.",
    },
    {
      title: "Authorization and tool access",
      body: "Pipecat gives application code full control over tool use. Teams implement policy checks, credential storage, token lifetime and audit logging. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.",
    },
    {
      title: "Deployment trade-offs",
      body: "Pipecat suits teams that want custom pipeline logic, transport flexibility and full control over provider choices. Teams own production deployment, scaling, observability and upgrades. Kegryn targets teams that want a packaged telephony runtime with a built-in authorization layer and customer-owned providers. Teams that choose Kegryn trade pipeline flexibility for a managed runtime and built-in identity controls.",
    },
  ],
  sources: [
    "https://docs.pipecat.ai/pipecat/get-started/introduction",
    "https://docs.pipecat.ai/pipecat/telephony/overview",
    "https://docs.pipecat.ai/pipecat/deployment/overview",
    "https://github.com/pipecat-ai/pipecat",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;

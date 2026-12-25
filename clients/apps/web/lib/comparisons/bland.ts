import type { Comparison } from "./types";

export const bland = {
  name: "Bland AI",
  category: "managed",
  description: "Managed voice automation",
  overview:
    "Bland offers managed voice automation with its own model stack and a single per-minute talk-time rate. Kegryn focuses on separately owned provider accounts and task-scoped authorization.",
  rows: [
    {
      label: "Architecture",
      kegryn:
        "Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides.",
      competitor:
        "Managed voice platform with Bland's own speech-to-text, language model and text-to-speech stack, plus support for customer telephony.",
    },
    {
      label: "Telephony",
      kegryn:
        "Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs.",
      competitor:
        "Calls connect through Bland-provided numbers or customer telephony. Number rental, carrier minutes and transfer time are billed separately from talk time.",
    },
    {
      label: "Models and voices",
      kegryn:
        "Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider.",
      competitor:
        "Model, transcription and voice are bundled into one talk-time rate. The stack is Bland's own, so model provider choice is limited.",
    },
    {
      label: "Pricing model",
      kegryn:
        "Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers.",
      competitor:
        "Start: $0/mo and $0.14/min. Build: $299/mo and $0.12/min. Scale: $499/mo and $0.11/min. Enterprise: custom. Transfer time costs $0.03 to $0.05/min extra.",
    },
    {
      label: "Authorization",
      kegryn:
        "Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls.",
      competitor:
        "Teams define tools in the agent configuration. Review how tool credentials are scoped and authorized during a call.",
    },
    {
      label: "Data and privacy",
      kegryn:
        "Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign.",
      competitor:
        "Enterprise adds dedicated infrastructure, BAA and SSO. Lower tiers use shared infrastructure. Review recording retention, redaction and data isolation for the chosen plan.",
    },
    {
      label: "Deployment",
      kegryn:
        "Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans.",
      competitor:
        "One published rate per connected minute covers the model stack. Telephony and transfers stay separate. Model operations are bundled, which reduces integration work.",
    },
    {
      label: "Best fit",
      kegryn:
        "Teams that need a voice agent runtime and a separate authorization layer for real-world actions.",
      competitor:
        "Teams that want a single per-minute rate with the model stack included and high outbound call volume.",
    },
  ],
  sections: [
    {
      title: "Architecture",
      body: "Bland offers a managed voice platform with its own speech-to-text, language model and text-to-speech stack. It supports inbound and outbound voice automation and customer telephony. Kegryn provides a telephony runtime with a separate authorization boundary, and it keeps carrier, model and storage accounts with the customer.",
    },
    {
      title: "Telephony",
      body: "Bland calls connect through Bland-provided numbers or customer telephony. Phone number rental, carrier minutes and transfer time are billed separately from talk time. Transfer time costs $0.05/min on Start, $0.04/min on Build and $0.03/min on Scale. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account.",
    },
    {
      title: "Pricing and runtime economics",
      body: "Bland charges one rate per connected minute that includes speech recognition, language model and voice. Start has no monthly platform fee and costs $0.14/min talk time, with 10 concurrent calls and 100 calls per day. Build costs $299/mo and $0.12/min talk time, with 50 concurrent calls and 2,000 calls per day. Scale costs $499/mo and $0.11/min talk time, with 100 concurrent calls and 5,000 calls per day. Enterprise is custom. Transfer time costs $0.05/min on Start, $0.04/min on Build and $0.03/min on Scale. Telephony, phone numbers and taxes are additional.",
    },
    {
      title: "Security and data ownership",
      body: "Bland lists enterprise isolation and security controls. Enterprise includes dedicated infrastructure, BAA and SSO, while lower tiers use shared infrastructure. Voice cloning is included on the published plans, with 1 voice on Start, 5 on Build and 15 on Scale, so review consent and policy requirements. Kegryn lists call-bound identity, always-on PII redaction and customer-owned storage on paid plans. Compare actual data flows, retention and authorization requirements for each platform.",
    },
    {
      title: "Authorization and tool access",
      body: "Bland agents can call tools and APIs defined in the agent configuration. Teams should review where tool credentials are stored, how credentials are scoped to a call and how actions are logged. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.",
    },
    {
      title: "Deployment trade-offs",
      body: "Bland bundles model operations into one per-minute rate, which reduces integration work and narrows model provider choice. Kegryn separates model selection and billing, giving teams more responsibility for provider integration and more control over provider accounts. Teams that choose Bland should review number costs, transfer rates, call caps and voice cloning rules. Teams that choose Kegryn should plan for separate carrier, model and storage agreements.",
    },
  ],
  sources: [
    "https://www.bland.ai/pricing",
    "https://www.bland.ai/ai-information",
    "https://kegryn.com/pricing",
  ],
} satisfies Comparison;

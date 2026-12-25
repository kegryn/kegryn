# Kegryn vs. Bland AI

## Managed voice automation

Bland offers managed voice automation with its own model stack and a single per-minute talk-time rate. Kegryn focuses on separately owned provider accounts and task-scoped authorization.

## Comparison

| Dimension | Kegryn | Bland AI |
| :--- | :--- | :--- |
| Architecture | Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides. | Managed voice platform with Bland's own speech-to-text, language model and text-to-speech stack, plus support for customer telephony. |
| Telephony | Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs. | Calls connect through Bland-provided numbers or customer telephony. Number rental and carrier minutes are billed separately from talk time. Transfer time costs $0.05/min on Start and $0.04/min on Build when using Bland telephony, and bring your own telephony (BYOT) customers do not pay transfer fees. |
| Models and voices | Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider. | Model, transcription and voice are bundled into one talk-time rate. The stack uses Bland's closed-source models with no bring your own model (BYOM) option. |
| Pricing model | Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly usage credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers. | Start: $0/mo and $0.14/min. Build: $299/mo and $0.12/min. Enterprise: custom. Transfer time costs $0.05/min on Start and $0.04/min on Build with Bland telephony, and BYOT customers do not pay transfer fees. |
| Authorization | Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls. | Agents use tools defined in the agent configuration. Review how tool credentials are scoped and authorized during a call; Bland does not mint call-bound ephemeral tokens. |
| Data and privacy | Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. | Enterprise adds dedicated infrastructure, BAA and SSO. Bland lists SOC 2 Type II, HIPAA with a BAA on Enterprise, PCI DSS v4.0.1 self-attestation, GDPR and FedRAMP 20x Class C (Moderate). Lower tiers use shared infrastructure. Review recording retention, redaction and data isolation for the chosen plan. |
| Deployment | Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans. | One published rate per connected minute covers the model stack. Telephony and transfers stay separate. Enterprise adds VPC, on-prem or air-gapped deployment options. Model operations are bundled, which reduces integration work. |
| Best fit | Teams that need a voice agent runtime and a separate authorization layer for real-world actions. | Teams that want a single per-minute rate with the model stack included and high outbound call volume. |

## Architecture and security

### Zero standing agent credentials

Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action. Authorization is a separate decision. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

### Infrastructure sovereignty

Bring your own SIP carrier (BYOC), model providers (BYOM) and S3-compatible audio storage (BYOS, paid plans). Provider accounts keep their own billing, data agreements and limits. Provider ownership does not by itself guarantee data residency or regulatory compliance.

### Production privacy and telephony

All plans list telephony-native voice activity detection for 8 kHz and 16 kHz audio inputs and always-on PII redaction. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. Redaction is not the same as zero data retention.

### Architecture

Bland offers a managed voice platform with its own speech-to-text, language model and text-to-speech stack. It supports inbound and outbound voice automation and customer telephony. Kegryn provides a telephony runtime with a separate authorization boundary, and it keeps carrier, model and storage accounts with the customer.

### Security and data ownership

Bland lists SOC 2 Type II, HIPAA with a BAA on Enterprise, PCI DSS v4.0.1 self-attestation, GDPR and FedRAMP 20x Class C (Moderate). Enterprise adds dedicated infrastructure, BAA, SSO and VPC, on-prem or air-gapped deployment options, while lower tiers use shared infrastructure. Voice cloning is included on the published plans, with 1 voice on Start and 5 on Build, so review consent and policy requirements. Bland uses its own closed-source models without bring your own model support, and tools use standard agent configuration rather than call-bound ephemeral token minting. Kegryn lists call-bound identity, always-on PII redaction and customer-owned storage on paid plans. Compare actual data flows, retention and authorization requirements for each platform.

### Authorization and tool access

Bland agents can call tools and APIs defined in the agent configuration. Teams should review where tool credentials are stored, how credentials are scoped to a call and how actions are logged. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

## Telephony and deployment

### Telephony

Bland calls connect through Bland-provided numbers or customer telephony. Phone number rental, carrier minutes and transfer time are billed separately from talk time. Transfer time costs $0.05/min on Start and $0.04/min on Build when using Bland telephony, and BYOT customers do not pay transfer fees. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account.

### Deployment trade-offs

Bland bundles model operations into one per-minute rate, which reduces integration work and narrows model provider choice. Kegryn separates model selection and billing, giving teams more responsibility for provider integration and more control over provider accounts. Teams that choose Bland should review number costs, transfer rates, call caps and voice cloning rules. Teams that choose Kegryn should plan for separate carrier, model and storage agreements.

## Runtime economics

### Pricing and runtime economics

Bland charges one rate per connected minute that includes speech recognition, language model and voice. Start has no monthly platform fee and costs $0.14/min talk time, with 10 concurrent calls, 100 calls per day and 1 voice. Build costs $299/mo and $0.12/min talk time, with 50 concurrent calls, 2,000 calls per day and 5 voices. Enterprise is custom. Transfer time costs $0.05/min on Start and $0.04/min on Build when using Bland telephony, and BYOT customers do not pay transfer fees. Outbound calls on Bland telephony have a $0.015 minimum charge per attempt, and failed attempts pay the same minimum, so short or failed high-volume campaigns can cost more than the per-minute rates suggest. Telephony, phone numbers and taxes are additional.

### Kegryn plans and billing limits

Sandbox is $0 and includes 5 concurrent sessions, 1 seat, 24-hour log retention and a prepaid wallet with a $10 minimum top-up. Core is $99/mo and includes 15 concurrent sessions, 3 seats, 7-day log retention and $70 in non-rolling monthly credit. Shield is $499/mo and includes 50 concurrent sessions, 10 seats, 30-day log retention, configurable token TTL from 1 to 9 seconds and $375 in non-rolling monthly credit. Sovereign is custom with a $2,500+/mo minimum commitment, 250+ dedicated sessions and volume rates. Extra concurrency costs $12 per session per month on Core and Shield. BYOC SIP is included on every plan. BYOS audio storage is included on paid plans. Billing and applicable taxes are handled by Paddle.

### Kegryn cost model

Kegryn charges $0.03 per runtime minute and $0.001 per minted token, plus the monthly plan fee, which includes monthly usage credits on Core ($70) and Shield ($375). At 10,000 runtime minutes and 10,000 minted tokens, metered usage is $310 ($300 runtime plus $10 in tokens). On Core, the monthly bill is $339 after the $70 credit ($99 + $310 - $70). On Shield, the monthly bill is $434 after the $375 credit ($499 + $310 - $375). These figures exclude taxes, concurrency add-ons and external carrier, model and storage costs. They are illustrative and not an equivalent all-in quote for another platform.

## Sources

Competitor references are provided for verification. Pricing and capabilities may change. Kegryn figures follow its published pricing model; implementation has not been independently audited.

- https://www.bland.ai/pricing
- https://www.bland.ai/ai-information
- https://www.bland.ai/trust-security
- https://docs.bland.ai/platform/billing
- https://kegryn.com/pricing

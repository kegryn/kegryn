# Kegryn vs. Pipecat

## Composable agent pipelines

Pipecat offers composable open-source pipelines for voice and multimodal agents, including video, images and UI control. Kegryn focuses on a packaged telephony runtime for SIP voice and a built-in authorization boundary.

## Comparison

| Dimension | Kegryn | Pipecat |
| :--- | :--- | :--- |
| Architecture | Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides. | Open-source Python framework for real-time voice and multimodal agents. Pipelines connect speech, language and transport services in one process or across servers. |
| Telephony | Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs. | Telephony through Twilio, Telnyx, Plivo and Exotel over WebSocket, any SIP trunk through SIPTransport, or Daily PSTN. Advanced call control needs SIP or WebRTC transport. |
| Models and voices | Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider. | Bring any speech-to-text, language model and text-to-speech provider. Pipecat includes no provider credits, so each provider is billed directly. |
| Pricing model | Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers. | The framework is free under BSD-2. Production costs include hosting, media transport, model providers, storage and engineering time. Pipecat Cloud is a separate managed option. |
| Authorization | Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls. | Tool authorization, policy evaluation and credential scope are implemented by the application team. |
| Data and privacy | Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. | Data retention, redaction and storage are controlled by the services the team connects. Review each provider and transport in the pipeline. |
| Deployment | Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans. | Self-hosted, Pipecat Cloud or custom infrastructure. Teams own transport, scaling, observability and upgrades. |
| Best fit | Teams that need a voice agent runtime and a separate authorization layer for real-world actions. | Teams building custom voice or multimodal pipelines who want full control over pipeline logic, transports and provider choices. |

## Architecture and security

### Zero standing agent credentials

Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action. Authorization is a separate decision. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

### Infrastructure sovereignty

Bring your own SIP carrier (BYOC), model providers (BYOM) and S3-compatible audio storage (BYOS, paid plans). Provider accounts keep their own billing, data agreements and limits. Provider ownership does not by itself guarantee data residency or regulatory compliance.

### Production privacy and telephony

All plans list telephony-native voice activity detection for 8 kHz and 16 kHz audio inputs and always-on PII redaction. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. Redaction is not the same as zero data retention.

### Architecture

Pipecat is an open-source Python framework for composing AI services, network transports and audio processing. It supports voice agents and runs on your own infrastructure or on Pipecat Cloud. Kegryn provides a packaged telephony runtime with a separate authorization boundary for tool calls, and it keeps carrier, model and storage accounts with the customer.

### Security and data ownership

Application teams should evaluate tool authorization, data retention, redaction and storage in their chosen stack. Pipecat does not dictate model, storage or carrier providers, so data flows depend on the services the team connects. Kegryn lists call-bound identity, ephemeral token minting, always-on PII redaction and customer-owned audio storage on paid plans as runtime features.

### Authorization and tool access

Pipecat gives application code full control over tool use. Teams implement policy checks, credential storage, token lifetime and audit logging. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

## Telephony and deployment

### Telephony

Pipecat connects to telephony through Twilio, Telnyx, Plivo and Exotel over WebSocket, through any SIP trunk with SIPTransport, or through Daily PSTN. WebSocket telephony offers basic call control managed by the provider and does not cover transfers or reconnects. SIP and WebRTC transports provide full call control, including transfers, forwarding and multi-party calls. Teams must deploy and scale the telephony integration and media transport. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account.

### Deployment trade-offs

Pipecat suits teams that want custom pipeline logic, transport flexibility and full control over provider choices. Teams own production deployment, scaling, observability and upgrades. Kegryn targets teams that want a packaged telephony runtime with a built-in authorization layer and customer-owned providers. Teams that choose Kegryn trade pipeline flexibility for a managed runtime and built-in identity controls.

## Runtime economics

### Pricing and runtime economics

The Pipecat framework is free to use under the BSD-2 license. Production costs include hosting or Pipecat Cloud, media transport, speech and language model providers, storage and operational engineering. Pipecat Cloud is a separate managed option with its own pricing. Kegryn charges $0.03 per runtime minute and $0.001 per minted token plus the monthly plan fee, which includes monthly usage credits on Core ($70) and Shield ($375). Its carrier, model and storage costs stay in customer accounts.

### Kegryn plans and billing limits

Sandbox is $0 and includes 5 concurrent sessions, 1 seat, 24-hour log retention and a prepaid wallet with a $10 minimum top-up. Core is $99/mo and includes 15 concurrent sessions, 3 seats, 7-day log retention and $70 in non-rolling monthly credit. Shield is $499/mo and includes 50 concurrent sessions, 10 seats, 30-day log retention, configurable token TTL from 1 to 9 seconds and $375 in non-rolling monthly credit. Sovereign is custom with a $2,500+/mo minimum commitment, 250+ dedicated sessions and volume rates. Extra concurrency costs $12 per session per month on Core and Shield. BYOC SIP is included on every plan. BYOS audio storage is included on paid plans. Billing and applicable taxes are handled by Paddle.

### Kegryn cost model

Kegryn charges $0.03 per runtime minute and $0.001 per minted token, plus the monthly plan fee, which includes monthly usage credits on Core ($70) and Shield ($375). At 10,000 runtime minutes and 10,000 minted tokens, metered usage is $310 ($300 runtime plus $10 in tokens). On Core, the monthly bill is $339 after the $70 credit ($99 + $310 - $70). On Shield, the monthly bill is $434 after the $375 credit ($499 + $310 - $375). These figures exclude taxes, concurrency add-ons and external carrier, model and storage costs. They are illustrative and not an equivalent all-in quote for another platform.

## Sources

Competitor references are provided for verification. Pricing and capabilities may change. Kegryn figures follow its published pricing model; implementation has not been independently audited.

- https://docs.pipecat.ai/pipecat/get-started/introduction
- https://docs.pipecat.ai/pipecat/telephony/overview
- https://docs.pipecat.ai/pipecat/deployment/overview
- https://github.com/pipecat-ai/pipecat
- https://kegryn.com/pricing

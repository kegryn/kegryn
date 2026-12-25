# Kegryn vs. LiveKit Agents

## Real-time agent infrastructure

LiveKit offers an open-source agent framework with cloud or self-hosted deployment. Kegryn focuses on a packaged telephony runtime with built-in call-bound authorization.

## Comparison

| Dimension | Kegryn | LiveKit Agents |
| :--- | :--- | :--- |
| Architecture | Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides. | Open-source framework for real-time audio, video and text agents. Agents run on LiveKit Cloud or on infrastructure you operate. |
| Telephony | Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs. | SIP telephony through LiveKit Phone Numbers or third-party SIP trunks. LiveKit Cloud includes one US local number, then charges rental and per-minute inbound or SIP rates. |
| Models and voices | Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider. | LiveKit Inference or external speech, language and voice providers. Inference credits are included in each plan, and external provider costs stay separate. |
| Pricing model | Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers. | Build: $0 with 1,000 agent minutes. Ship: from $50/mo with 5,000 minutes, then $0.01/min. Scale: from $500/mo with 50,000 minutes, then $0.01/min. Enterprise: custom. |
| Authorization | Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls. | Tokens control room and participant access. Tool authorization for business actions remains application code. |
| Data and privacy | Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. | Agent observability data is deleted 30 days after a session ends. LiveKit Inference is zero data retention on all plans by default, which covers prompts, audio and model outputs sent through Inference, not observability data. Export of session recordings, transcripts, traces and logs to cloud storage is marked Coming soon on Ship, Scale and Enterprise, and not included on Build. AWS Assume Role for S3 egress is available on Enterprise. Recording and observability are metered resources on LiveKit Cloud. |
| Deployment | Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans. | LiveKit Cloud provides managed scaling and per-second metering. Self-hosting shifts cost to compute, networking, operations and model providers. |
| Best fit | Teams that need a voice agent runtime and a separate authorization layer for real-world actions. | Code-first teams building real-time voice, video or multimodal agents that want deployment flexibility. |

## Architecture and security

### Zero standing agent credentials

Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action. Authorization is a separate decision. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

### Infrastructure sovereignty

Bring your own SIP carrier (BYOC), model providers (BYOM) and S3-compatible audio storage (BYOS, paid plans). Provider accounts keep their own billing, data agreements and limits. Provider ownership does not by itself guarantee data residency or regulatory compliance.

### Production privacy and telephony

All plans list telephony-native voice activity detection for 8 kHz and 16 kHz audio inputs and always-on PII redaction. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. Redaction is not the same as zero data retention.

### Architecture

LiveKit Agents is an open-source framework for real-time audio, video and text agents. It supports SIP telephony, self-hosted servers and managed cloud deployment. Kegryn provides a packaged telephony runtime with a separate authorization boundary for tool calls, and it keeps carrier, model and storage accounts with the customer.

### Security and data ownership

Compare room access controls, application tool authorization, recording policies and PII handling. LiveKit room tokens grant access to rooms and participants. LiveKit Cloud deletes agent observability data 30 days after a session ends. LiveKit Inference is zero data retention on all plans by default, but that covers prompts, audio and model outputs sent through Inference, not stored observability data. Export of observability artifacts to your own cloud storage is marked Coming soon on Ship, Scale and Enterprise, and not included on Build. AWS Assume Role for S3 egress is available on Enterprise. Kegryn lists call-bound identity, scoped ephemeral tokens, always-on PII redaction and customer-owned audio storage on paid plans. Room access and tool authorization solve different problems, so review both layers for any voice agent that takes real actions.

### Authorization and tool access

LiveKit gives application code control over tool use. Teams implement policy checks, credential storage and audit logging in their agent code. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

## Telephony and deployment

### Telephony

LiveKit supports SIP telephony through LiveKit Phone Numbers or third-party SIP trunks. LiveKit Cloud plans include one US local number, then charge $1/mo per additional number. US local inbound minutes have an allowance of 50 on Build, 100 on Ship and 1,000 on Scale, then $0.01/min on Ship and Scale. Third-party SIP minutes have an allowance of 1,000 on Build, 5,000 on Ship and 50,000 on Scale, then $0.004/min on Ship and $0.003/min on Scale plus carrier costs. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account.

### Deployment trade-offs

LiveKit suits code-first multimodal applications and teams that want deployment control across cloud and self-hosted environments. Kegryn targets teams seeking a packaged telephony runtime and identity layer with customer-owned providers. LiveKit teams own more application code and operational work. Kegryn teams own provider selection and integration for models and telephony.

## Runtime economics

### Pricing and runtime economics

LiveKit Cloud meters agent session time in one-second increments with a 10-second minimum per session. Build is free and includes 1,000 agent session minutes, 5 concurrent sessions and 1 deployment. Ship costs from $50/mo and includes 5,000 agent session minutes, 20 concurrent sessions and 2 deployments, then $0.01/min. Scale costs from $500/mo and includes 50,000 agent session minutes, up to 600 concurrent sessions starting at 50 and 4 deployments, then $0.01/min. Enterprise is custom. LiveKit Inference credits are $2.50 on Build, $5 on Ship and $50 on Scale. Self-hosting shifts costs to compute, networking, operations and model providers. A framework license is not a complete deployment cost.

### Kegryn plans and billing limits

Sandbox is $0 and includes 5 concurrent sessions, 1 seat, 24-hour log retention and a prepaid wallet with a $10 minimum top-up. Core is $99/mo and includes 15 concurrent sessions, 3 seats, 7-day log retention and $70 in non-rolling monthly credit. Shield is $499/mo and includes 50 concurrent sessions, 10 seats, 30-day log retention, configurable token TTL from 1 to 9 seconds and $375 in non-rolling monthly credit. Sovereign is custom with a $2,500+/mo minimum commitment, 250+ dedicated sessions and volume rates. Extra concurrency costs $12 per session per month on Core and Shield. BYOC SIP is included on every plan. BYOS audio storage is included on paid plans. Billing and applicable taxes are handled by Paddle.

### Kegryn cost model

Kegryn charges $0.03 per runtime minute and $0.001 per minted token, plus the monthly plan fee, which includes monthly usage credits on Core ($70) and Shield ($375). At 10,000 runtime minutes and 10,000 minted tokens, metered usage is $310 ($300 runtime plus $10 in tokens). On Core, the monthly bill is $339 after the $70 credit ($99 + $310 - $70). On Shield, the monthly bill is $434 after the $375 credit ($499 + $310 - $375). These figures exclude taxes, concurrency add-ons and external carrier, model and storage costs. They are illustrative and not an equivalent all-in quote for another platform.

## Sources

Competitor references are provided for verification. Pricing and capabilities may change. Kegryn figures follow its published pricing model; implementation has not been independently audited.

- https://docs.livekit.io/agents/
- https://docs.livekit.io/deploy/admin/billing
- https://docs.livekit.io/deploy/admin/quotas-and-limits/
- https://docs.livekit.io/testing/observability/insights
- https://docs.livekit.io/agents/models/inference
- https://livekit.com/pricing
- https://kegryn.com/pricing

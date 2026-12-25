# Kegryn vs. Vapi

## Flexible voice orchestration

Vapi focuses on managed voice orchestration and provider integrations. Kegryn focuses on the authorization boundary between an agent and sensitive business systems, with customer-owned carrier, model and storage accounts.

## Comparison

| Dimension | Kegryn | Vapi |
| :--- | :--- | :--- |
| Architecture | Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides. | Managed voice orchestration with interchangeable speech, language and voice models. Customer-supplied provider credentials are supported. |
| Telephony | Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs. | Vapi-provided numbers are included by package: 1 on Usage only, 5 on Core and 10 on Pro. External carriers such as Twilio connect through provider integrations. |
| Models and voices | Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider. | Full model catalogue with pass-through billing at provider cost. Speech-to-text, language model and voice are billed separately. |
| Pricing model | Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers. | Usage only: $0.05/min Vapi hosting plus model and telephony costs. Core: $29/mo. Pro: 10% of Vapi hosting fees with a $999/mo minimum. Premier: custom. |
| Authorization | Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls. | Tool and function calling with API connections. Confirm how credentials are scoped per call and how tool access is audited. |
| Data and privacy | Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. | Zero data retention is available on Core and Pro, but not on Usage only. With zero data retention, Vapi keeps call history, cost, latency, billing and usage metadata, but does not keep recordings, transcripts, messages, summaries or detailed call logs. Without it, raw call data is retained for 14 days on Usage only, 30 days on Core and 180 days on Pro. |
| Deployment | Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans. | Managed hosting with pass-through model costs. Teams that need separately owned carrier, model and storage accounts should compare provider ownership and data flow. |
| Best fit | Teams that need a voice agent runtime and a separate authorization layer for real-world actions. | Teams that want managed orchestration and access to many model and speech providers. |

## Architecture and security

### Zero standing agent credentials

Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action. Authorization is a separate decision. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

### Infrastructure sovereignty

Bring your own SIP carrier (BYOC), model providers (BYOM) and S3-compatible audio storage (BYOS, paid plans). Provider accounts keep their own billing, data agreements and limits. Provider ownership does not by itself guarantee data residency or regulatory compliance.

### Production privacy and telephony

All plans list telephony-native voice activity detection for 8 kHz and 16 kHz audio inputs and always-on PII redaction. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. Redaction is not the same as zero data retention.

### Architecture

Vapi provides managed voice orchestration with interchangeable speech-to-text, language and voice models, including customer-supplied provider credentials. It also provides call history, testing tools and monitoring in a hosted dashboard. Kegryn provides a telephony runtime with a separate authorization boundary for tool calls, and it keeps carrier, model and storage accounts with the customer.

### Security and data ownership

Zero data retention is included on Core and Pro and is not available on Usage only. You enable it in the Vapi Dashboard, and it applies to every call in the organization. With zero data retention, Vapi keeps call history, cost, latency, billing and usage metadata, but does not keep recordings, transcripts, messages, summaries or detailed call logs. Without zero data retention, raw call data is kept for 14 days on Usage only, 30 days on Core and 180 days on Pro. HIPAA and extended data retention are available as add-ons. HIPAA and zero data retention are mutually exclusive. Compare retention settings, data add-ons and tool credential scope rather than assuming that either platform lacks security controls.

### Authorization and tool access

Vapi agents can call tools and connect to external APIs. Teams should review where tool credentials are stored, whether credentials are shared across calls, and how tool calls are logged. Kegryn separates the model decision from authorization. The runtime checks live call state and policy, then issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

## Telephony and deployment

### Telephony

Vapi includes Vapi-provided phone numbers by package: 1 number on Usage only, 5 numbers on Core and 10 numbers on Pro. External telephony providers such as Twilio, Vonage and Telnyx connect through provider integrations, and their transport charges remain separate. Kegryn connects to your SIP carrier through BYOC so that carrier choice, numbers and PSTN minutes stay in your account.

### Deployment trade-offs

Vapi is attractive for teams that want managed orchestration and a wide model catalogue with pass-through provider billing. Kegryn targets teams that want separately owned carrier, model and storage accounts plus call-bound tool identity. Neither choice removes the need to review data processing terms, provider limits and compliance obligations.

## Runtime economics

### Pricing and runtime economics

Usage only has no monthly package fee and charges $0.05/min for Vapi hosting, excluding model, voice, transcriber and telephony costs. Usage-only accounts include $5 in free credits, 4 concurrent calls and 1 Vapi phone number. Core costs $29/mo and includes 10 concurrent calls, 5 phone numbers and 30 days of raw data retention. Pro costs 10% of Vapi hosting fees with a $999/mo minimum and includes 30 concurrent calls, 10 phone numbers, 180 days of raw data retention and role-based access control. Premier is quoted by sales. Zero data retention is included on Core and Pro as an organization-wide setting that stops Vapi from keeping call content after a call ends, while operational metadata such as call history and billing remains. Model and provider costs are passed through at provider rates, so the total per minute depends on the models and telephony providers you choose.

### Kegryn plans and billing limits

Sandbox is $0 and includes 5 concurrent sessions, 1 seat, 24-hour log retention and a prepaid wallet with a $10 minimum top-up. Core is $99/mo and includes 15 concurrent sessions, 3 seats, 7-day log retention and $70 in non-rolling monthly credit. Shield is $499/mo and includes 50 concurrent sessions, 10 seats, 30-day log retention, configurable token TTL from 1 to 9 seconds and $375 in non-rolling monthly credit. Sovereign is custom with a $2,500+/mo minimum commitment, 250+ dedicated sessions and volume rates. Extra concurrency costs $12 per session per month on Core and Shield. BYOC SIP is included on every plan. BYOS audio storage is included on paid plans. Billing and applicable taxes are handled by Paddle.

### Kegryn cost model

Kegryn charges $0.03 per runtime minute and $0.001 per minted token, plus the monthly plan fee, which includes monthly usage credits on Core ($70) and Shield ($375). At 10,000 runtime minutes and 10,000 minted tokens, metered usage is $310 ($300 runtime plus $10 in tokens). On Core, the monthly bill is $339 after the $70 credit ($99 + $310 - $70). On Shield, the monthly bill is $434 after the $375 credit ($499 + $310 - $375). These figures exclude taxes, concurrency add-ons and external carrier, model and storage costs. They are illustrative and not an equivalent all-in quote for another platform.

## Sources

Competitor references are provided for verification. Pricing and capabilities may change. Kegryn figures follow its published pricing model; implementation has not been independently audited.

- https://vapi.ai/pricing
- https://docs.vapi.ai/billing/pricing-and-success-packages
- https://docs.vapi.ai/billing/manage-packages-and-add-ons
- https://docs.vapi.ai/security-and-privacy/zero-data-retention
- https://kegryn.com/pricing

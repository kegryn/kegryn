# Kegryn vs. Retell AI

## Managed voice agent deployment

Retell focuses on managed voice agent deployment with pay-as-you-go component pricing. Kegryn focuses on teams that need control over carrier, model and storage accounts and authorization of real-world actions.

## Comparison

| Dimension | Kegryn | Retell AI |
| :--- | :--- | :--- |
| Architecture | Telephony runtime with a separate authorization boundary. The model proposes an action and policy decides. | Managed voice agents with configurable language model, voice and telephony options for inbound and outbound phone calls. |
| Telephony | Bring your own SIP carrier (BYOC) for inbound and outbound calls. Telephony-native VAD supports 8 kHz and 16 kHz audio inputs. | Bring your own SIP trunk or custom telephony at no Retell telephony charge, with carrier costs separate. Managed Twilio telephony costs $0.015/min for US numbers. |
| Models and voices | Bring your own model providers (BYOM). Speech, language and voice providers are selected and billed separately. Capabilities vary by provider. | Itemized per-minute rates. Voice infrastructure is $0.055/min, platform voices start at $0.015/min and ElevenLabs voices cost more. Language models are priced by model. |
| Pricing model | Monthly platform fee plus metered runtime minutes and minted tokens. Plans range from $0 Sandbox to custom Sovereign. Core ($99/mo) includes $70 in monthly runtime credit and Shield ($499/mo) includes $375. Runtime is $0.03/min and tokens cost $0.001 each. BYOC and BYOM costs stay with your providers. | Pay as you go with no published monthly platform fee. Voice infrastructure is $0.055/min plus voice, language model and telephony. Voice agents start at $0.07/min before language model and telephony charges. |
| Authorization | Call-bound identity. The runtime verifies live call state, evaluates policy and mints short-lived, task-scoped tokens for permitted tool calls. | Agents can run tools and workflows defined in the platform. Confirm how credentials are stored and scoped for each call. |
| Data and privacy | Always-on PII redaction on all plans. Audio storage in your own S3-compatible bucket on paid plans. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. | PII removal is a published add-on at $0.01/min. Review log retention, recording storage and data handling for the selected plan separately. |
| Deployment | Managed runtime with customer-owned carrier, model and storage accounts. Storage is available on paid plans. | Managed deployment with published component rates. Retell handles orchestration while model, voice and telephony remain configurable. |
| Best fit | Teams that need a voice agent runtime and a separate authorization layer for real-world actions. | Teams that want a managed voice agent platform with transparent per-component pricing. |

## Architecture and security

### Zero standing agent credentials

Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action. Authorization is a separate decision. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

### Infrastructure sovereignty

Bring your own SIP carrier (BYOC), model providers (BYOM) and S3-compatible audio storage (BYOS, paid plans). Provider accounts keep their own billing, data agreements and limits. Provider ownership does not by itself guarantee data residency or regulatory compliance.

### Production privacy and telephony

All plans list telephony-native voice activity detection for 8 kHz and 16 kHz audio inputs and always-on PII redaction. Log retention is 24 hours on Sandbox, 7 days on Core, 30 days on Shield and custom on Sovereign. Redaction is not the same as zero data retention.

### Architecture

Retell provides managed voice agents with custom telephony support and configurable language model and voice choices. Agents can handle inbound and outbound calls, transfers and tool use in a hosted platform. Kegryn provides a telephony runtime with a separate authorization boundary, and it keeps carrier, model and storage accounts with the customer.

### Security and data ownership

Retell lists PII removal as an add-on at $0.01/min. Evaluate redaction coverage, log retention, recording storage and data handling for the selected plan independently. Redaction is not equivalent to zero retention. Kegryn lists always-on PII redaction on all plans and customer-owned audio storage on paid plans. Review the data processing terms of each provider and each carrier you connect.

### Authorization and tool access

Retell agents can run tools and workflows configured in the platform. Teams should confirm where tool credentials are stored, how credentials are scoped to a call and how tool calls are logged. Kegryn separates the model decision from authorization. The runtime verifies live call state, evaluates policy and issues a short-lived, task-scoped token for a permitted tool invocation. Token TTL is configurable from 1 to 9 seconds on Shield and Sovereign.

## Telephony and deployment

### Telephony

Retell supports customer SIP trunks and custom telephony at no Retell telephony charge. Managed Twilio telephony costs $0.015/min for US numbers, and carrier minutes remain separate. Kegryn connects to your SIP carrier through BYOC, so carrier choice, numbers and PSTN minutes stay in your account. Both approaches leave carrier billing and number portability with the telephony provider.

### Deployment trade-offs

Retell suits teams seeking managed agent deployment with transparent component pricing. Kegryn targets teams prioritizing separately owned carrier, model and storage accounts and call-bound tool identity. Teams that choose Retell should review carrier ownership, model billing and retention settings before production use. Teams that choose Kegryn take on provider selection and integration for models and telephony.

## Runtime economics

### Pricing and runtime economics

Retell uses pay as you go pricing with no published monthly platform fee. Voice infrastructure costs $0.055/min. Voices start at $0.015/min for platform and partner voices, and some ElevenLabs voices cost more. Language models are listed with per-minute rates by model, and telephony is billed separately. Retell quotes all-in voice agents from $0.07/min, with the total driven by the model, voice and telephony choices. New accounts get $10 in free credits and 20 concurrent calls are included on the self-serve plan. PII removal costs an additional $0.01/min. Retell also scales per-minute LLM charges above 4,000 input tokens per turn, in proportion to tokens divided by 4,000, whereas BYOM keeps model token billing directly with your provider.

### Kegryn plans and billing limits

Sandbox is $0 and includes 5 concurrent sessions, 1 seat, 24-hour log retention and a prepaid wallet with a $10 minimum top-up. Core is $99/mo and includes 15 concurrent sessions, 3 seats, 7-day log retention and $70 in non-rolling monthly credit. Shield is $499/mo and includes 50 concurrent sessions, 10 seats, 30-day log retention, configurable token TTL from 1 to 9 seconds and $375 in non-rolling monthly credit. Sovereign is custom with a $2,500+/mo minimum commitment, 250+ dedicated sessions and volume rates. Extra concurrency costs $12 per session per month on Core and Shield. BYOC SIP is included on every plan. BYOS audio storage is included on paid plans. Billing and applicable taxes are handled by Paddle.

### Kegryn cost model

Kegryn charges $0.03 per runtime minute and $0.001 per minted token, plus the monthly plan fee, which includes monthly usage credits on Core ($70) and Shield ($375). At 10,000 runtime minutes and 10,000 minted tokens, metered usage is $310 ($300 runtime plus $10 in tokens). On Core, the monthly bill is $339 after the $70 credit ($99 + $310 - $70). On Shield, the monthly bill is $434 after the $375 credit ($499 + $310 - $375). These figures exclude taxes, concurrency add-ons and external carrier, model and storage costs. They are illustrative and not an equivalent all-in quote for another platform.

## Sources

Competitor references are provided for verification. Pricing and capabilities may change. Kegryn figures follow its published pricing model; implementation has not been independently audited.

- https://www.retellai.com/pricing
- https://www.retellai.com/pricing-calculator
- https://docs.retellai.com/accounts/billing-exceptions
- https://www.retellai.com/blog/cloudtalk-alternatives
- https://kegryn.com/pricing

# Kegryn Pricing

> Carrier-grade runtime & zero-trust identity for deploying autonomous voice agents.

Kegryn uses a transparent, unbundled pricing model: bring your own SIP carrier (**BYOC**), models (**BYOM**), and S3-compatible audio storage (**BYOS**). Pay a flat monthly base fee for platform features and concurrency, plus metered usage drawn down from your included credit or prepaid wallet.

## Plans

| Feature | Sandbox | Core | Shield | Sovereign |
| :--- | :--- | :--- | :--- | :--- |
| Monthly base price | $0 | $99 | $499 | Custom ($2,500+/mo commit) |
| Included usage credit | $1 one-time¹ | $70 / mo (non-rolling) | $375 / mo (non-rolling) | Contracted |
| Prepaid wallet top-up | $10 min | $10 min | $10 min | Contracted |
| Runtime audio / proxy | $0.03 / min | $0.03 / min | $0.03 / min | Volume rate |
| Ephemeral token minting | $0.001 / token | $0.001 / token | $0.001 / token | Volume rate |
| Concurrent live sessions | 5 (test) | 15 (+$12/session/mo, cap 25) | 50 (+$12/session/mo) | 250+ dedicated |
| Team seats | 1 | 3 | 10 | Custom |
| BYOC SIP | Included | Included | Included | Included |
| Call-bound identity & 8 kHz VAD | Included | Included | Included | Included |
| PII redaction | Always-on (default rules) | Always-on (configurable entities) | Always-on (custom rules & policies) | Always-on (custom + export controls) |
| BYOS audio storage | — | Included | Included | Included |
| Token TTL & scope policies | Default | Standard | Custom policies | Custom + hardware-backed |
| Audit exports & SIEM / OTel | — | 7-day logs | 30-day + SIEM / OTel streaming | Custom retention + dedicated pipeline |
| Support | Community | Email | Priority email | Dedicated channel |

¹ **Sandbox free credit:** One-time **$1.00** wallet credit after email verification (~25–30 blended minutes at $0.03/min + $0.001/token); once used, add a $10 minimum prepaid wallet top-up or upgrade to Core.

## Metered Usage & Billing Rules

- **Runtime audio / proxy:** `$0.03 / min` across Sandbox, Core, and Shield. Volume rates available on Sovereign.
- **Ephemeral token minting:** `$0.001 / token` minted on every verified tool invocation across Sandbox, Core, and Shield.
- **Concurrent session add-ons:** `+$12 / session / mo` on Core (capped at 25 total concurrent sessions) and Shield (uncapped add-ons).
- **Non-rolling monthly credits:** Included monthly credits ($70 on Core, $375 on Shield) reset each billing cycle and do not roll over.
- **Prepaid wallet top-ups:** Minimum `$10` top-up when included credits are exhausted.
- **Merchant of Record:** Billing and applicable buyer taxes/VAT are handled by Paddle.

## API & Platform Notes

- **Unversioned API:** `https://api.kegryn.com` (no `/v1` prefix or date headers). Changes are additive whenever possible, with at least 30 days' advance notice before any breaking change.
- **No vendor lock-in:** Carrier minutes, LLM/STT/TTS model tokens, and S3 storage costs are billed directly by your own providers (BYOC / BYOM / BYOS).

## Links

- Homepage: [https://kegryn.com](https://kegryn.com)
- Documentation: [https://docs.kegryn.com](https://docs.kegryn.com)
- Console: [https://console.kegryn.com](https://console.kegryn.com)
- Compare runtimes: [https://kegryn.com/compare](https://kegryn.com/compare)

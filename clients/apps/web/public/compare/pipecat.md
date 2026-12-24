# Kegryn vs. Pipecat

## Composable agent pipelines

Pipecat offers composable agent pipelines. Kegryn focuses on a packaged telephony runtime and authorization boundary.

## Zero standing agent credentials

Kegryn is designed to verify live call state, evaluate authorization policy and issue short-lived, task-scoped credentials for permitted tool invocations. The model proposes an action; authorization is a separate decision.

## Infrastructure sovereignty

Bring your own SIP carrier, models and S3-compatible audio storage (on paid plans). Provider ownership does not by itself guarantee data residency or regulatory compliance.

## Production privacy and telephony

Kegryn lists native 8 kHz VAD and always-on PII redaction across plans. These features do not establish a latency advantage or compliance certification.

## Architecture

Pipecat is an open-source Python framework for composing AI services, network transports and audio processing. It supports phone agents and self-hosted or cloud deployment.

## Pricing and runtime economics

The BSD-2 licensed framework is free to use. Budget separately for hosting, transport, model providers, storage and operational engineering.

## Kegryn cost model

Kegryn Core is listed at $99/month with $70 in non-rolling usage credit, $0.03 per runtime minute and $0.001 per minted token. At 10,000 minutes and 10,000 tokens, metered usage is $310 and the platform bill is $339 after credit, excluding taxes, concurrency add-ons and external carrier, model and storage costs. This is illustrative, not an equivalent all-in competitor quote.

## Security and data ownership

Application teams should evaluate tool authorization, data retention and redaction in their chosen stack. Kegryn lists call-bound identity, ephemeral token minting and PII redaction as runtime features.

## Deployment trade-offs

Pipecat suits teams wanting custom pipeline logic and transport flexibility. Kegryn targets teams seeking a packaged telephony runtime and identity layer.

## Sources

Competitor references are provided for verification. Kegryn figures are from its supplied pricing model; implementation has not been independently audited.

- https://docs.pipecat.ai/pipecat/get-started/introduction
- https://kegryn.com/pricing.md

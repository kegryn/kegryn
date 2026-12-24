export const pricingTiers = [
  {
    "name": "Sandbox",
    "description": "For development and testing.",
    "price": "Free",
    "period": null,
    "details": {
      "Monthly base price": "$0",
      "Included usage credit": "None",
      "Prepaid wallet top-up": "$10 min",
      "Runtime audio / proxy": "$0.03 / min",
      "Ephemeral token minting": "$0.001 / token",
      "Concurrent live sessions": "5 (test)",
      "Team seats": "1",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Not included",
      "Configurable token TTL (1–9s)": "Not included",
      "Log retention": "24 hours",
      "Support": "Community"
    }
  },
  {
    "name": "Core",
    "description": "For production deployments.",
    "price": "$99",
    "period": "/mo",
    "details": {
      "Monthly base price": "$99",
      "Included usage credit": "$70 / mo (non-rolling)",
      "Prepaid wallet top-up": "$10 min",
      "Runtime audio / proxy": "$0.03 / min",
      "Ephemeral token minting": "$0.001 / token",
      "Concurrent live sessions": "15 (+$12/session/mo, cap 25)",
      "Team seats": "3",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Included",
      "Configurable token TTL (1–9s)": "Not included",
      "Log retention": "7 days",
      "Support": "Email"
    }
  },
  {
    "name": "Shield",
    "description": "For scaling voice workloads.",
    "price": "$499",
    "period": "/mo",
    "details": {
      "Monthly base price": "$499",
      "Included usage credit": "$375 / mo (non-rolling)",
      "Prepaid wallet top-up": "$10 min",
      "Runtime audio / proxy": "$0.03 / min",
      "Ephemeral token minting": "$0.001 / token",
      "Concurrent live sessions": "50 (+$12/session/mo, up to 250 extra)",
      "Team seats": "10",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Included",
      "Configurable token TTL (1–9s)": "Included",
      "Log retention": "30 days",
      "Support": "Priority email"
    }
  },
  {
    "name": "Sovereign",
    "description": "For dedicated infrastructure.",
    "price": "Custom",
    "period": null,
    "details": {
      "Monthly base price": "Custom ($2,500+/mo commit)",
      "Included usage credit": "Contracted",
      "Prepaid wallet top-up": "Contracted",
      "Runtime audio / proxy": "Volume rate",
      "Ephemeral token minting": "Volume rate",
      "Concurrent live sessions": "250+ dedicated",
      "Team seats": "Custom",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Included",
      "Configurable token TTL (1–9s)": "Included",
      "Log retention": "Custom",
      "Support": "Dedicated channel"
    }
  }
] as const;

export type PricingTier = (typeof pricingTiers)[number];

export const comparisonFeatures = [
  "Monthly base price",
  "Included usage credit",
  "Prepaid wallet top-up",
  "Runtime audio / proxy",
  "Ephemeral token minting",
  "Concurrent live sessions",
  "Team seats",
  "BYOC SIP",
  "Call-bound identity & 8 kHz VAD",
  "PII redaction",
  "BYOS audio storage",
  "Configurable token TTL (1–9s)",
  "Log retention",
  "Support"
] as const;

export const meteredRates = {
  runtime: "$0.03 / min",
  token: "$0.001 / token",
  concurrency: "$12 / session / mo",
  minimumTopUp: "$10",
} as const;

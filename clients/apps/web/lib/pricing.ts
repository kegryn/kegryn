export const pricingTiers = [
  {
    "name": "Sandbox",
    "description": "For development and testing.",
    "price": "Free",
    "period": null,
    "details": {
      "Monthly base price": "$0",
      "Prepaid wallet top-up": "$10 min",
      "Runtime audio / proxy": "$0.03 / min",
      "Ephemeral token minting": "$0.001 / token",
      "Team seats": "1",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Not included",
      "Configurable token TTL (1–9s)": "Not included",
      "Log retention": "24 hours",
      "Support": "Community"
    },
    "concurrency": {
      "included": 5,
      "additional": 0,
      "additionalPrice": null,
      "dedicated": false
    },
    "monthlyCredit": 0,
    "features": [
      "5 concurrent sessions",
      "1 team seat",
      "24-hour log retention",
      "Community support"
    ]
  },
  {
    "name": "Core",
    "description": "For production deployments.",
    "price": "$99",
    "period": "/mo",
    "details": {
      "Monthly base price": "$99",
      "Prepaid wallet top-up": "$10 min",
      "Runtime audio / proxy": "$0.03 / min",
      "Ephemeral token minting": "$0.001 / token",
      "Team seats": "3",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Included",
      "Configurable token TTL (1–9s)": "Not included",
      "Log retention": "7 days",
      "Support": "Email"
    },
    "concurrency": {
      "included": 15,
      "additional": 10,
      "additionalPrice": 12,
      "dedicated": false
    },
    "monthlyCredit": 70,
    "features": [
      "15 concurrent sessions",
      "3 team seats",
      "7-day log retention",
      "Email support"
    ]
  },
  {
    "name": "Shield",
    "description": "For scaling voice workloads.",
    "price": "$499",
    "period": "/mo",
    "details": {
      "Monthly base price": "$499",
      "Prepaid wallet top-up": "$10 min",
      "Runtime audio / proxy": "$0.03 / min",
      "Ephemeral token minting": "$0.001 / token",
      "Team seats": "10",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Included",
      "Configurable token TTL (1–9s)": "Included",
      "Log retention": "30 days",
      "Support": "Priority email"
    },
    "concurrency": {
      "included": 50,
      "additional": 250,
      "additionalPrice": 12,
      "dedicated": false
    },
    "monthlyCredit": 375,
    "features": [
      "50 concurrent sessions",
      "10 team seats",
      "30-day log retention",
      "Priority email support"
    ]
  },
  {
    "name": "Sovereign",
    "description": "For dedicated infrastructure.",
    "price": "Custom",
    "period": null,
    "details": {
      "Monthly base price": "Custom ($2,500+/mo commit)",
      "Prepaid wallet top-up": "Contracted",
      "Runtime audio / proxy": "Volume rate",
      "Ephemeral token minting": "Volume rate",
      "Team seats": "Custom",
      "BYOC SIP": "Included",
      "Call-bound identity & 8 kHz VAD": "Included",
      "PII redaction": "Always-on",
      "BYOS audio storage": "Included",
      "Configurable token TTL (1–9s)": "Included",
      "Log retention": "Custom",
      "Support": "Dedicated channel"
    },
    "concurrency": {
      "included": 250,
      "additional": null,
      "additionalPrice": null,
      "dedicated": true
    },
    "monthlyCredit": null,
    "features": [
      "250+ dedicated sessions",
      "Custom team seats",
      "Custom log retention",
      "Dedicated support channel"
    ]
  }
] as const;

export type PricingTier = (typeof pricingTiers)[number];

export const comparisonFeatures = [
  "Monthly base price",
  "Prepaid wallet top-up",
  "Runtime audio / proxy",
  "Ephemeral token minting",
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

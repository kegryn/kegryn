import "server-only";

import {
  createPrivateKey,
  randomUUID,
  sign as signBytes
} from "node:crypto";

import { env } from "@/env";

const ASSERTION_LIFETIME_SECONDS = 60;

type IdentityClaims = {
  iss: string;
  aud: string;
  sub: string;
  iat: number;
  exp: number;
  jti: string;
};

function encode(value: string | Buffer): string {
  return Buffer.from(value).toString("base64url");
}

function getSigningKey() {
  if (!env.BFF_IDENTITY_PRIVATE_KEY) {
    throw new Error("BFF identity signing key is not configured.");
  }

  if (!env.BFF_IDENTITY_KEY_ID) {
    throw new Error("BFF identity key ID is not configured.");
  }

  const pem = env.BFF_IDENTITY_PRIVATE_KEY.replace(/\\n/g, "\n");
  const key = createPrivateKey(pem);

  if (key.asymmetricKeyType !== "ed25519") {
    throw new Error("BFF identity signing key must be Ed25519.");
  }

  return {
    key,
    keyId: env.BFF_IDENTITY_KEY_ID
  };
}

export function createIdentityAssertion(subject: string): string {
  if (!subject) {
    throw new Error("An authenticated subject is required.");
  }

  const now = Math.floor(Date.now() / 1000);
  const { key, keyId } = getSigningKey();

  const header = {
    alg: "EdDSA",
    typ: "JWT",
    kid: keyId
  };

  const claims: IdentityClaims = {
    iss: env.BFF_IDENTITY_ISSUER ?? env.BETTER_AUTH_URL,
    aud: env.BFF_IDENTITY_AUDIENCE ?? "kegryn-api",
    sub: subject,
    iat: now,
    exp: now + ASSERTION_LIFETIME_SECONDS,
    jti: randomUUID()
  };

  const signingInput = `${encode(JSON.stringify(header))}.${encode(JSON.stringify(claims))}`;
  const signature = signBytes(null, Buffer.from(signingInput), key);

  return `${signingInput}.${encode(signature)}`;
}

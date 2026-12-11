import "server-only";

import {
  createPrivateKey,
  type KeyObject,
  randomUUID,
  sign as signBytes,
} from "node:crypto";

import { env } from "@/env";

const ASSERTION_LIFETIME_SECONDS = 10;

type IdentityClaims = {
  iss: string;
  aud: string;
  sub: string;
  sid: string;
  email: string;
  name: string;
  iat: number;
  exp: number;
  jti: string;
};

function readSigningKey(pem: string, expectedType: string): KeyObject {
  const key = createPrivateKey(pem.replace(/\\n/g, "\n"));
  if (key.asymmetricKeyType !== expectedType) {
    throw new Error(`BFF identity signing key must be ${expectedType}.`);
  }
  return key;
}

const signingKey = readSigningKey(env.BFF_IDENTITY_PRIVATE_KEY, "ed25519");
const mlDsaSigningKey = env.BFF_IDENTITY_ML_DSA_PRIVATE_KEY
  ? readSigningKey(env.BFF_IDENTITY_ML_DSA_PRIVATE_KEY, "ml-dsa-65")
  : undefined;

function encode(value: string | Buffer): string {
  return Buffer.from(value).toString("base64url");
}

export function createIdentityAssertion(
  subject: string,
  sessionId: string,
  email: string,
  name: string,
): string {
  if (!subject || !sessionId || !email) {
    throw new Error("An authenticated user and session are required.");
  }

  const now = Math.floor(Date.now() / 1000);

  const claims: IdentityClaims = {
    iss: env.BETTER_AUTH_URL.replace(/\/+$/, ""),
    aud: "kegryn-api",
    sub: subject,
    sid: sessionId,
    email,
    name,
    iat: now,
    exp: now + ASSERTION_LIFETIME_SECONDS,
    jti: randomUUID(),
  };

  const payload = encode(JSON.stringify(claims));
  if (mlDsaSigningKey) {
    const signatures = [
      signPayload(payload, "Ed25519", "kegryn-bff+jwt", signingKey),
      signPayload(payload, "ML-DSA-65", "kegryn-bff+jwt", mlDsaSigningKey),
    ];
    return `hybrid.${encode(JSON.stringify({ payload, signatures }))}`;
  }

  const legacy = signPayload(payload, "EdDSA", "JWT", signingKey);
  return `${legacy.protected}.${payload}.${legacy.signature}`;
}

function signPayload(
  payload: string,
  algorithm: "EdDSA" | "Ed25519" | "ML-DSA-65",
  type: "JWT" | "kegryn-bff+jwt",
  key: KeyObject,
) {
  const protectedHeader = encode(
    JSON.stringify({
      alg: algorithm,
      typ: type,
      kid: env.BFF_IDENTITY_KEY_ID,
    }),
  );
  const signature = signBytes(
    null,
    Buffer.from(`${protectedHeader}.${payload}`),
    key,
  );
  return { protected: protectedHeader, signature: encode(signature) };
}

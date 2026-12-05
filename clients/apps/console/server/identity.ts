import "server-only";

import {
  createPrivateKey,
  randomUUID,
  sign as signBytes,
  type KeyObject
} from "node:crypto";

import { env } from "@/env";

const ASSERTION_LIFETIME_SECONDS = 10;

type IdentityClaims = {
  iss: string;
  aud: string;
  sub: string;
  sid: string;
  iat: number;
  exp: number;
  jti: string;
};

type SigningKey = {
  key: KeyObject;
  keyId: string;
};

let signingKey: SigningKey | undefined;

function encode(value: string | Buffer): string {
  return Buffer.from(value).toString("base64url");
}

function getSigningKey(): SigningKey {
  if (signingKey) {
    return signingKey;
  }

  if (!env.BFF_IDENTITY_PRIVATE_KEY || !env.BFF_IDENTITY_KEY_ID) {
    throw new Error("BFF identity signing configuration is incomplete.");
  }

  const pem = env.BFF_IDENTITY_PRIVATE_KEY.replace(/\\n/g, "\n");
  const key = createPrivateKey(pem);

  if (key.asymmetricKeyType !== "ed25519") {
    throw new Error("BFF identity signing key must be Ed25519.");
  }

  signingKey = {
    key,
    keyId: env.BFF_IDENTITY_KEY_ID
  };

  return signingKey;
}

export function createIdentityAssertion(
  subject: string,
  sessionId: string
): string {
  if (!subject || !sessionId) {
    throw new Error("An authenticated user and session are required.");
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
    sid: sessionId,
    iat: now,
    exp: now + ASSERTION_LIFETIME_SECONDS,
    jti: randomUUID()
  };

  const signingInput = `${encode(JSON.stringify(header))}.${encode(JSON.stringify(claims))}`;
  const signature = signBytes(null, Buffer.from(signingInput), key);

  return `${signingInput}.${encode(signature)}`;
}

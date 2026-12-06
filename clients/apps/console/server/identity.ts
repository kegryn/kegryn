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
  email: string;
  email_verified: boolean;
  name: string;
  iat: number;
  exp: number;
  jti: string;
};

type RevocationClaims = {
  iss: string;
  aud: "kegryn-session-revocation";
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

export function createSessionRevocationAssertion(sessionId: string): string {
  if (!sessionId) {
    throw new Error("A Better Auth session ID is required.");
  }

  const now = Math.floor(Date.now() / 1000);
  const { key, keyId } = getSigningKey();
  const header = {
    alg: "EdDSA",
    typ: "JWT",
    kid: keyId
  };
  const claims: RevocationClaims = {
    iss: env.BETTER_AUTH_URL.replace(/\/+$/, ""),
    aud: "kegryn-session-revocation",
    sid: sessionId,
    iat: now,
    exp: now + 30,
    jti: randomUUID()
  };

  const signingInput = `${encode(JSON.stringify(header))}.${encode(JSON.stringify(claims))}`;
  const signature = signBytes(null, Buffer.from(signingInput), key);

  return `${signingInput}.${encode(signature)}`;
}

export function createIdentityAssertion(
  subject: string,
  sessionId: string,
  email: string,
  emailVerified: boolean,
  name: string
): string {
  if (!subject || !sessionId || !email || !emailVerified) {
    throw new Error("A verified authenticated user and session are required.");
  }

  const now = Math.floor(Date.now() / 1000);
  const { key, keyId } = getSigningKey();

  const header = {
    alg: "EdDSA",
    typ: "JWT",
    kid: keyId
  };

  const claims: IdentityClaims = {
    iss: env.BETTER_AUTH_URL.replace(/\/+$/, ""),
    aud: "kegryn-api",
    sub: subject,
    sid: sessionId,
    email,
    email_verified: emailVerified,
    name,
    iat: now,
    exp: now + ASSERTION_LIFETIME_SECONDS,
    jti: randomUUID()
  };

  const signingInput = `${encode(JSON.stringify(header))}.${encode(JSON.stringify(claims))}`;
  const signature = signBytes(null, Buffer.from(signingInput), key);

  return `${signingInput}.${encode(signature)}`;
}

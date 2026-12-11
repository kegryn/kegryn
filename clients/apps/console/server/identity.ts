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

const signingKey: { key: KeyObject; keyId: string } = (() => {
  const pem = env.BFF_IDENTITY_PRIVATE_KEY.replace(/\\n/g, "\n");
  const key = createPrivateKey(pem);

  if (key.asymmetricKeyType !== "ml-dsa-65") {
    throw new Error("BFF identity signing key must be ML-DSA-65.");
  }

  return {
    key,
    keyId: env.BFF_IDENTITY_KEY_ID,
  };
})();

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

  const header = {
    alg: "ML-DSA-65",
    typ: "JWT",
    kid: signingKey.keyId,
  };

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

  const signingInput = `${encode(JSON.stringify(header))}.${encode(JSON.stringify(claims))}`;
  const signature = signBytes(null, Buffer.from(signingInput), signingKey.key);

  return `${signingInput}.${encode(signature)}`;
}

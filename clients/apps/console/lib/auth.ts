import "server-only";

import { MagicLink } from "@kegryn/email";
import { betterAuth } from "better-auth";
import { prismaAdapter } from "better-auth/adapters/prisma";
import { magicLink } from "better-auth/plugins";
import { createElement } from "react";

import { env } from "@/env";
import { prisma } from "@/lib/prisma";
import { reloop } from "@/lib/reloop";

const magicLinkMinutes = 5;

export const auth = betterAuth({
  appName: "Kegryn",
  baseURL: env.BETTER_AUTH_URL,
  secret: env.BETTER_AUTH_SECRET,
  trustedOrigins: [env.BETTER_AUTH_URL],
  database: prismaAdapter(prisma, {
    provider: "postgresql",
  }),
  socialProviders: {
    ...(env.GOOGLE_CLIENT_ID && env.GOOGLE_CLIENT_SECRET
      ? {
          google: {
            clientId: env.GOOGLE_CLIENT_ID,
            clientSecret: env.GOOGLE_CLIENT_SECRET,
          },
        }
      : {}),
    ...(env.GITHUB_CLIENT_ID && env.GITHUB_CLIENT_SECRET
      ? {
          github: {
            clientId: env.GITHUB_CLIENT_ID,
            clientSecret: env.GITHUB_CLIENT_SECRET,
          },
        }
      : {}),
  },
  session: {
    expiresIn: 60 * 60 * 24 * 7,
    updateAge: 60 * 60 * 24,
  },
  advanced: {
    defaultCookieAttributes: {
      httpOnly: true,
      sameSite: "lax",
      secure: process.env.NODE_ENV === "production",
    },
  },
  plugins: [
    magicLink({
      expiresIn: magicLinkMinutes * 60,
      sendMagicLink: async ({ email, url }) => {
        await reloop.mail.send({
          from: env.RELOOP_FROM,
          to: email,
          subject: "Sign in to Kegryn",
          react: createElement(MagicLink, {
            url,
            expiresInMinutes: magicLinkMinutes,
          }),
        });
      },
    }),
  ],
});

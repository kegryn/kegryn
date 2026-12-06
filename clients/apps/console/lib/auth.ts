import "server-only";

import { betterAuth } from "better-auth";
import { prismaAdapter } from "better-auth/adapters/prisma";
import { magicLink } from "better-auth/plugins";

import { env } from "@/env";
import { prisma } from "@/lib/prisma";
import { reloop } from "@/lib/reloop";
import { propagateSessionRevocation } from "@/server/revocation";

export const auth = betterAuth({
  appName: "Kegryn",
  baseURL: env.BETTER_AUTH_URL,
  secret: env.BETTER_AUTH_SECRET,
  trustedOrigins: [env.BETTER_AUTH_URL],
  database: prismaAdapter(prisma, {
    provider: "postgresql"
  }),
  socialProviders: {
    ...(env.GOOGLE_CLIENT_ID && env.GOOGLE_CLIENT_SECRET
      ? {
          google: {
            clientId: env.GOOGLE_CLIENT_ID,
            clientSecret: env.GOOGLE_CLIENT_SECRET
          }
        }
      : {}),
    ...(env.GITHUB_CLIENT_ID && env.GITHUB_CLIENT_SECRET
      ? {
          github: {
            clientId: env.GITHUB_CLIENT_ID,
            clientSecret: env.GITHUB_CLIENT_SECRET
          }
        }
      : {})
  },
  session: {
    expiresIn: 60 * 60 * 24 * 7,
    updateAge: 60 * 60 * 24
  },
  databaseHooks: {
    session: {
      delete: {
        after: async (session) => {
          try {
            await propagateSessionRevocation(session.id);
          } catch (error) {
            // The session is already deleted; outstanding BFF assertions are short-lived.
            console.error(
              "Failed to propagate Better Auth session revocation to the Go backend.",
              error
            );
          }
        }
      }
    }
  },
  advanced: {
    defaultCookieAttributes: {
      httpOnly: true,
      sameSite: "lax",
      secure: process.env.NODE_ENV === "production"
    }
  },
  plugins: [
    magicLink({
      expiresIn: 5 * 60,
      sendMagicLink: async ({ email, url }) => {
        await reloop.mail.send({
          from: env.RELOOP_FROM,
          to: email,
          subject: "Sign in to Kegryn",
          text: `Use this link to sign in to Kegryn: ${url}`,
          html: `<p>Use the link below to sign in to Kegryn.</p><p><a href="${url}">Sign in to Kegryn</a></p><p>This link expires in five minutes.</p>`
        });
      }
    })
  ]
});

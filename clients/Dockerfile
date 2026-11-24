FROM oven/bun:1 AS base
WORKDIR /app

# 1. Prune workspace to only the target app and its dependencies
FROM base AS pruner
ARG APP_NAME
RUN bun add -g turbo
COPY . .
RUN turbo prune ${APP_NAME} --docker

# 2. Install dependencies and build the app
FROM base AS builder
ARG APP_NAME
ENV NODE_ENV=production

COPY --from=pruner /app/out/json/ .
COPY --from=pruner /app/out/bun.lock ./bun.lock
RUN bun install --frozen-lockfile

COPY --from=pruner /app/out/full/ .
RUN bunx turbo run build --filter=${APP_NAME}

# 3. Minimal production runtime image
FROM oven/bun:1-slim AS runner
ARG APP_NAME
ARG PORT=3000
ENV NODE_ENV=production
ENV PORT=${PORT}
ENV HOSTNAME="0.0.0.0"

WORKDIR /app
RUN addgroup --system --gid 1001 nextjs && adduser --system --uid 1001 nextjs

COPY --from=builder --chown=nextjs:nextjs /app/apps/${APP_NAME}/.next/standalone ./
COPY --from=builder --chown=nextjs:nextjs /app/apps/${APP_NAME}/.next/static ./apps/${APP_NAME}/.next/static
COPY --from=builder --chown=nextjs:nextjs /app/apps/${APP_NAME}/public ./apps/${APP_NAME}/public

USER nextjs
EXPOSE ${PORT}

CMD ["sh", "-c", "bun ./apps/${APP_NAME}/server.js"]
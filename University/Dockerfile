# syntax=docker/dockerfile:1

# ---------- Base ----------
FROM node:20-alpine AS base
WORKDIR /app
RUN npm install -g pnpm@9

# ---------- Dependencies ----------
FROM base AS deps
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

# ---------- Build ----------
FROM base AS builder

# NEXT_PUBLIC_* values are compiled into the client bundle, so they must be
# supplied at build time. Override with --build-arg for another environment.
ARG NEXT_PUBLIC_GO_API_URL=https://api.cloudlab.works
ARG NEXT_PUBLIC_API_URL=https://api.cloudlab.works
ARG NEXT_PUBLIC_SERPER_API_URL=https://api.cloudlab.works
ARG NEXT_PUBLIC_GRE_API_URL=https://gre-b.cloudlab.works
ARG NEXT_PUBLIC_SITE_URL=https://toprankinguniversity.com
ENV NEXT_PUBLIC_GO_API_URL=$NEXT_PUBLIC_GO_API_URL
ENV NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL
ENV NEXT_PUBLIC_SERPER_API_URL=$NEXT_PUBLIC_SERPER_API_URL
ENV NEXT_PUBLIC_GRE_API_URL=$NEXT_PUBLIC_GRE_API_URL
ENV NEXT_PUBLIC_SITE_URL=$NEXT_PUBLIC_SITE_URL
ENV NEXT_TELEMETRY_DISABLED=1

COPY --from=deps /app/node_modules ./node_modules
COPY . .

RUN pnpm build

# ---------- Runner (standalone) ----------
FROM node:20-alpine AS runner
WORKDIR /app

ENV NODE_ENV=production
ENV PORT=3000
ENV HOSTNAME=0.0.0.0
ENV NEXT_TELEMETRY_DISABLED=1
ENV TZ=Asia/Kolkata

RUN apk add --no-cache tzdata
RUN addgroup --system --gid 1001 nodejs && adduser --system --uid 1001 nextjs

COPY --from=builder --chown=nextjs:nodejs /app/public ./public
COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static

USER nextjs

EXPOSE 3000

CMD ["node", "server.js"]

ARG NODE_VERSION=24.24.0
FROM docker.io/library/node:${NODE_VERSION}-bookworm-slim AS frontend
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN corepack enable && pnpm install --frozen-lockfile
COPY . .
ARG PUBLIC_ANALYTICS_ENABLED
ARG PUBLIC_ANALYTICS_PRIVACY_URL
ARG PUBLIC_UMAMI_SCRIPT_URL
ARG PUBLIC_GA_MEASUREMENT_ID
ARG PUBLIC_UMAMI_WEBSITE_ID
RUN pnpm exec vp run build:ssr \
    && test -s public/build/manifest.json \
    && test -s bootstrap/ssr/app.js \
    && pnpm prune --prod

FROM docker.io/library/golang:1.27.5-bookworm AS go-build
WORKDIR /app
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/halo-cms .
FROM docker.io/library/node:${NODE_VERSION}-bookworm-slim AS runtime
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=frontend /app/package.json ./
COPY --from=frontend /app/node_modules ./node_modules
COPY --from=frontend /app/public ./public
COPY --from=frontend /app/bootstrap/ssr ./bootstrap/ssr
COPY resources/views ./resources/views
COPY docker-entrypoint.sh /usr/local/bin/halo-cms-entrypoint
RUN chmod 755 /usr/local/bin/halo-cms-entrypoint \
    && mkdir -p storage/app storage/logs \
    && chown -R node:node storage
USER node
EXPOSE 8000
ENTRYPOINT ["halo-cms-entrypoint"]
CMD ["serve", "--host", "0.0.0.0", "--port", "8000"]

FROM runtime AS local
COPY --from=go-build /out/halo-cms /usr/local/bin/halo-cms

FROM runtime AS production
COPY --from=go-build /out/halo-cms /usr/local/bin/halo-cms

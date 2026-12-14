# Mendwatch hub image. Build from the repository root:
#   docker build -f deploy/hub/Dockerfile -t mendwatch-hub .

FROM node:24-alpine AS assets
WORKDIR /src/hub
COPY hub/package.json hub/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY hub/ ./
RUN npm run build

FROM golang:1.27-alpine AS binary
ENV CGO_ENABLED=0 GOWORK=off
WORKDIR /src
COPY pkg/ pkg/
COPY hub/go.mod hub/go.sum hub/
RUN cd hub && go mod download
COPY hub/ hub/
COPY --from=assets /src/hub/public/build hub/public/build
ARG VERSION=dev
RUN cd hub && go build -trimpath -ldflags "-s -w -X app/internal/buildinfo.Version=$VERSION" -o /out/app .

FROM golang:1.27-alpine AS agent
ENV CGO_ENABLED=0 GOWORK=off
WORKDIR /src
COPY pkg/ pkg/
COPY agent/go.mod agent/go.sum agent/
RUN cd agent && go mod download
COPY agent/ agent/
COPY scripts/ scripts/
ARG VERSION=dev
RUN sh scripts/build-agent.sh /out/agent "$VERSION"

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
	&& addgroup -S mendwatch && adduser -S -G mendwatch -h /app mendwatch
WORKDIR /app
COPY --from=binary /out/app ./app
COPY --from=assets /src/hub/public ./public
# Outside storage/: the storage volume would hide a newer image's agent after an update.
COPY --from=agent /out/agent ./agent-dist
COPY deploy/hub/entrypoint.sh /usr/local/bin/mendwatch-entrypoint
RUN mkdir -p storage/app storage/framework storage/logs && chown -R mendwatch:mendwatch storage
USER mendwatch
ENV APP_ENV=production APP_DEBUG=false LOG_CHANNEL=stderr SERVER_HOST=0.0.0.0 SERVER_PORT=8000 \
	SESSION_DRIVER=database CACHE_STORE=database QUEUE_CONNECTION=database \
	MENDWATCH_AGENT_DIST=/app/agent-dist
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s CMD wget -q -O /dev/null http://127.0.0.1:8000/up || exit 1
ENTRYPOINT ["mendwatch-entrypoint"]
CMD ["server"]

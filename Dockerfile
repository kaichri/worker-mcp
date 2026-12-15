# syntax=docker/dockerfile:1

# Base images are pinned by digest. Update only after review.
ARG GO_IMAGE=golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1
ARG RUNTIME_IMAGE=alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2

FROM ${GO_IMAGE} AS deps
ENV GOFLAGS=-mod=readonly
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify

# Test stage: run explicitly with --target test. It is not part of the runtime image.
FROM ${GO_IMAGE} AS test
ENV GOFLAGS=-mod=readonly CGO_ENABLED=0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN gofmt -l . | tee /tmp/gofmt.txt && test ! -s /tmp/gofmt.txt
RUN go vet ./...
RUN go test ./...

# Race stage: qualification only, because the Windows host has no C toolchain.
FROM ${GO_IMAGE} AS race
ENV GOFLAGS=-mod=readonly CGO_ENABLED=1
RUN apk add --no-cache build-base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN go test -race ./...

FROM ${GO_IMAGE} AS build
ENV GOFLAGS=-mod=readonly CGO_ENABLED=0 GOOS=linux GOARCH=amd64
ARG VERSION=dev
ARG SOURCE_SHA=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/worker-mcp ./cmd/worker-mcp

FROM ${RUNTIME_IMAGE} AS runtime
ARG VERSION=dev
ARG SOURCE_SHA=unknown
LABEL org.opencontainers.image.title="worker-mcp" \
      org.opencontainers.image.description="Bounded inference MCP server with a cost reservation ledger" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${SOURCE_SHA}" \
      worker-mcp.ledger-downgrade="3-to-2"
RUN apk upgrade --no-cache \
 && apk add --no-cache ca-certificates tzdata \
 && addgroup -g 10001 -S worker \
 && adduser -D -u 10001 -G worker -h /tmp -s /sbin/nologin worker \
 && install -d -o 10001 -g 10001 -m 0700 /data \
 && install -d -o 10001 -g 10001 -m 0770 /run/worker-qoder
COPY --from=build /out/worker-mcp /usr/local/bin/worker-mcp
ENV HOME=/tmp
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD ["/usr/local/bin/worker-mcp", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/worker-mcp"]
CMD ["serve"]

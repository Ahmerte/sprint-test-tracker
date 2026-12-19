# syntax=docker/dockerfile:1
# Build stage
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Unit tests gate the image: a failing test fails the VibeHub build.
# Database tests skip here because TEST_DATABASE_URL is not set.
RUN CGO_ENABLED=0 go vet ./... && CGO_ENABLED=0 go test ./...
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server .

# Runtime stage
FROM alpine:3.21.10
# Upgrade base packages so security fixes are installed (build 20261212.1
# was blocked by busybox CVE-2026-140044 and zlib CVE-2026-4738).
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates
COPY --from=build /out/server /app/server
USER 65532:65532
ENV PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${PORT}/healthz" || exit 1
ENTRYPOINT ["/app/server"]

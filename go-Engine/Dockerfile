# syntax=docker/dockerfile:1

# ---------- Build Stage ----------
FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/main .

# ---------- Runtime Stage ----------
FROM alpine:3.20

RUN apk --no-cache add ca-certificates tzdata

RUN addgroup -S app && adduser -S app -G app

WORKDIR /app

# The QS scraper panel runs the prebuilt static binary from ./qs; the module
# source is included so `go run .` also works when a Go toolchain is mounted.
# Supplied as a named build context: --build-context qs=/path/to/qs
COPY --from=qs . /app/qs/

COPY --from=builder /out/main ./main

# Object storage configuration is supplied by the deployment environment
# (MINIO_ENDPOINT, MINIO_ACCESS_KEY, MINIO_SECRET_KEY, MINIO_BUCKET,
# MINIO_USE_SSL, PUBLIC_API_URL). Local ./uploads is only a dev fallback.
ENV QS_MODULE_DIR=/app/qs
ENV TZ=Asia/Kolkata

RUN mkdir -p /app/uploads && chown -R app:app /app
USER app

EXPOSE 9000

CMD ["./main"]

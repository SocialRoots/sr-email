# Build stage
FROM golang:1.25-alpine AS builder
RUN apk add --no-cache git ca-certificates
WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /go/bin/api ./cmd/api
RUN CGO_ENABLED=0 go build -o /go/bin/cron ./cmd/cron

# Runtime stage
FROM alpine:3.19
RUN apk add --no-cache ca-certificates

COPY --from=builder /go/bin/api /go/bin/api
COPY --from=builder /go/bin/cron /go/bin/cron
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

# Email templates + ESP config for the outbound engine (POST /email/send).
# The engine resolves the template root from settings.TemplatesDir =
# TEMPLATES_DIR; ship the tree so the runtime never depends on a mounted
# volume for rendering.
COPY templates/ /templates
ENV TEMPLATES_DIR=/templates

ENTRYPOINT ["/entrypoint.sh"]
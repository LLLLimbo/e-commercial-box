FROM golang:1.27.3-alpine AS builder

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

ARG APP_VERSION=dev
ARG APP_COMMIT=none
ARG APP_BUILD_TIME=unknown

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X e-commercial-box/server/backend/internal/version.Version=${APP_VERSION} -X e-commercial-box/server/backend/internal/version.Commit=${APP_COMMIT} -X e-commercial-box/server/backend/internal/version.BuildTime=${APP_BUILD_TIME}" \
    -o /out/api ./cmd/api

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S app && adduser -S -G app app

WORKDIR /app
COPY --from=builder /out/api /app/api
COPY migrations /app/migrations

USER app
EXPOSE 8080

ENTRYPOINT ["/app/api"]

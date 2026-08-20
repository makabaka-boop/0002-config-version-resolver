# syntax=docker/dockerfile:1
# Multi-platform build supporting linux/amd64 and linux/arm64.
FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/resolver ./cmd/server

FROM --platform=$TARGETPLATFORM alpine:3.19
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/resolver /app/resolver
EXPOSE 8080
ENTRYPOINT ["/app/resolver"]

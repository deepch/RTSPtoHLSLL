# Multi-arch image: Go cross-compiles on the build machine, so
# `docker buildx build --platform linux/amd64,linux/arm64,linux/arm/v7`
# needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH TARGETVARIANT VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /rtsptohlsll .

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /rtsptohlsll /app/rtsptohlsll
COPY config.json /app/config.json
# Let's Encrypt certificates (cert_cache) survive restarts in this volume.
VOLUME /app/certs
EXPOSE 8083 443
ENTRYPOINT ["/app/rtsptohlsll"]
CMD ["-config", "/app/config.json"]

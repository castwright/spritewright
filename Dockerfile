# Spritewright in a container: `docker build -t spritewright .`
# Releases publish this for amd64 and arm64 as ghcr.io/castwright/spritewright.
# docs/containers.md says how to run it.

# The overlay and the binary are built on the machine's own CPU and
# cross-compiled, so building for the other one needs no emulation.
FROM --platform=$BUILDPLATFORM node:22-alpine AS overlay
WORKDIR /src/overlay
COPY overlay/package.json overlay/package-lock.json ./
RUN npm ci
COPY overlay/ ./
COPY schemas/ /src/schemas/
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=overlay /src/overlay/dist/ overlay/dist/
ARG TARGETOS TARGETARCH VERSION=0.0.0-dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/spritewright . \
  && mkdir -p /out/data/packs && cp LICENSE NOTICE /out/

# No shell and no package manager: the binary, CA certificates for the emote
# services, and an unprivileged user (65532).
FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.source="https://github.com/castwright/spritewright" \
      org.opencontainers.image.description="Chat avatars that walk along the bottom of the stream" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
COPY --from=build /out/spritewright /out/LICENSE /out/NOTICE /
COPY --from=build --chown=65532:65532 /out/data /data
VOLUME /data
EXPOSE 3232
# Flags you add come after these, and the last one wins.
ENTRYPOINT ["/spritewright", "-addr", "0.0.0.0:3232", "-db", "/data/spritewright.db", "-config", "/data/config.json", "-packs", "/data/packs"]

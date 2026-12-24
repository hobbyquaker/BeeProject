# syntax=docker/dockerfile:1
#
# BeeProject as a container: one static binary with the web frontend inside, running as a user
# without rights, the data in the volume /data.
#
#   docker build -t beeproject --build-arg VERSION=$(git describe --tags --always) .
#   docker run -p 8080:8080 -v beeproject-data:/data -e BEE_BASE_URL=… -e BEE_OIDC_ISSUER=… … beeproject
#
# See compose.example.yml and README.md for the configuration. Both build stages run on the
# machine's own architecture and the binary is cross-compiled, so an image for another platform
# (docker buildx build --platform linux/amd64,linux/arm64) needs no emulation.

# 1. The web frontend (a static SvelteKit build).
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. The binary: pure Go (the SQLite driver needs no C), so it is static.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY docs/ docs/
COPY web/embed.go web/embed_placeholder.go web/
COPY --from=web /src/web/build web/build
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -tags webembed -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/beeproject ./cmd/beeproject \
    && mkdir /out/data

# 3. The image: no shell, no package manager; CA certificates and time zones come with the base.
FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.title="BeeProject" \
      org.opencontainers.image.description="Project management for private projects: renovations, hobbies, celebrations" \
      org.opencontainers.image.url="https://github.com/hobbyquaker/BeeProject" \
      org.opencontainers.image.source="https://github.com/hobbyquaker/BeeProject" \
      org.opencontainers.image.documentation="https://github.com/hobbyquaker/BeeProject/blob/main/docs/deployment.md" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
COPY LICENSE internal/licenses/THIRD-PARTY-LICENSES.txt /usr/share/licenses/beeproject/
COPY --from=build /out/beeproject /usr/local/bin/beeproject
# The data directory belongs to the unprivileged user (65532), also as a fresh named volume.
COPY --from=build --chown=65532:65532 /out/data /data
ENV BEE_DATA_DIR=/data \
    BEE_LISTEN=:8080
VOLUME /data
EXPOSE 8080
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/usr/local/bin/beeproject", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/beeproject"]

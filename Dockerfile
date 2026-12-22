# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27-alpine3.24 AS builder
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
WORKDIR /src
COPY go.mod .
COPY go.sum .
RUN go mod download
COPY . .
RUN  \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} go build -o /out/ ./cmd/... && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} go build -o /docker-entry ./docker/entrypoint

FROM --platform=$BUILDPLATFORM alpine:3.24 AS essentia-extractors
ARG VERSION="v2.1_beta2"
ARG TARGETARCH
WORKDIR /tmp
RUN if [ "$TARGETARCH" = "amd64" ]; then \
    apk add --no-cache curl tar; \
    curl -fL -o essentia-extractors.tar.gz https://essentia.upf.edu/extractors/essentia-extractors-${VERSION}-linux-x86_64.tar.gz; \
    tar -xzf essentia-extractors.tar.gz --strip-components=1 -- essentia-extractors-${VERSION}/streaming_extractor_music; \
    fi

# Collect just the pieces the shell-less final image needs. rsgain is dynamically
# linked, so copy its musl loader and shared library closure alongside it.
FROM alpine:3.24 AS runtime
RUN apk add --no-cache ca-certificates rsgain
RUN set -e; \
    mkdir -p /rootfs/etc/ssl/certs /rootfs/tmp /rootfs/root; \
    cp /etc/ssl/certs/ca-certificates.crt /rootfs/etc/ssl/certs/; \
    cp /etc/ssl/cert.pem /rootfs/etc/ssl/cert.pem; \
    if ldd /usr/bin/rsgain | grep -q 'not found'; then \
        echo "missing shared library for rsgain" >&2; \
        exit 1; \
    fi; \
    ldd /usr/bin/rsgain | awk '{ for (i = 1; i <= NF; i++) if ($i ~ /^\//) print $i }' | sort -u | \
        while read -r lib; do \
            dest="/rootfs${lib}"; \
            mkdir -p "$(dirname "$dest")"; \
            cp -L "$lib" "$dest"; \
        done; \
    mkdir -p /rootfs/usr/local/bin; \
    cp /usr/bin/rsgain /rootfs/usr/local/bin/rsgain; \
    chmod 1777 /rootfs/tmp; \
    chmod 700 /rootfs/root; \
    printf 'root:x:0:0:root:/root:/bin/sh\nnonroot:x:65532:65532:nonroot:/home/wrtag:/sbin/nologin\n' > /rootfs/etc/passwd; \
    printf 'root:x:0:\nnonroot:x:65532:\n' > /rootfs/etc/group

FROM scratch
LABEL org.opencontainers.image.source=https://github.com/sentriz/wrtag
ENV HOME=/root \
    PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
COPY --from=runtime /rootfs/ /
COPY --from=builder /out/* /usr/local/bin/
COPY --from=builder /docker-entry /docker-entry
COPY --from=essentia-extractors /tmp/streaming_extractor_music* /usr/local/bin/
ENTRYPOINT ["/docker-entry"]
CMD ["wrtagweb"]

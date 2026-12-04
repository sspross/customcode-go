# The image of a release: it copies the customcode-linux-<arch> binary that `make dist`
# wrote and builds nothing itself, so the binary inside is the one named in SHA256SUMS.
# The build context is the dist directory:
#
#   docker build --file Dockerfile --build-arg VERSION=<version> dist
#
# `make dist` is where every build input is produced: it builds the SPA and embeds it in
# the server binary, so the image carries the web interface with no stage in this file.

FROM scratch AS empty

# Static base: CA certificates, time zone data, /tmp and the numeric user 65532, no shell.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

ARG TARGETARCH
ARG VERSION=dev

LABEL org.opencontainers.image.title="customcode" \
      org.opencontainers.image.description="customcode server" \
      org.opencontainers.image.source="https://github.com/sspross/customcode-go" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${VERSION}"

COPY --chmod=0755 customcode-linux-${TARGETARCH} /usr/local/bin/customcode

# The data directory exists in the image and belongs to the user, so a fresh named
# volume mounted over it starts out writable by that user.
COPY --from=empty --chown=65532:65532 --chmod=0700 / /var/lib/customcode/

# The binary's default is loopback. Inside a container that would be unreachable through
# a published port, so the image binds every interface; publish the port to 127.0.0.1.
ENV CUSTOMCODE_DATA_DIR=/var/lib/customcode \
    CUSTOMCODE_LISTEN=0.0.0.0

VOLUME ["/var/lib/customcode"]
EXPOSE 8000
USER 65532:65532

ENTRYPOINT ["/usr/local/bin/customcode"]
CMD ["serve"]

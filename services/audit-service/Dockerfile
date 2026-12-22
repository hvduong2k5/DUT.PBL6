# Development/local image for the audit sink connector.
# The connector is configuration only, so there is no build stage: it runs on
# the official Redpanda Connect image.
ARG CONNECT_VERSION=4.124.0
FROM docker.redpanda.com/redpandadata/connect:${CONNECT_VERSION}

COPY --chmod=0644 connector/audit-sink.yaml /connect.yaml

# Official image ships no user, so run as an unprivileged numeric user.
USER 65532:65532

ENTRYPOINT ["/redpanda-connect"]
CMD ["run", "/connect.yaml"]

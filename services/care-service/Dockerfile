# syntax=docker/dockerfile:1
# Local artifact image. Build the three static Linux binaries first; see README.
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata wget && \
    addgroup -g 10001 -S appgroup && \
    adduser -u 10001 -S appuser -G appgroup
WORKDIR /app
ARG TARGETARCH
COPY --chown=10001:10001 --chmod=0555 bin/linux-${TARGETARCH}/care-service /app/care-service
COPY --chown=10001:10001 --chmod=0555 bin/linux-${TARGETARCH}/care-migrate /app/care-migrate
COPY --chown=10001:10001 --chmod=0555 bin/linux-${TARGETARCH}/care-return-intake-status /app/care-return-intake-status
USER appuser:appgroup
EXPOSE 8006
HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
    CMD wget -q -O /dev/null "http://127.0.0.1:${HTTP_PORT:-8006}/health/live" || exit 1
ENTRYPOINT ["/app/care-service"]


# Packages artifacts built by `release-build` in the devenv shell (out/), so
# images ship binaries from the same toolchain as development, CI, and e2e.
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETOS TARGETARCH
COPY out/${TARGETOS}/${TARGETARCH}/moonfeed /moonfeed
COPY --chown=65532:65532 --chmod=0700 out/empty-data /data
ENV ADMIN_HOST=0.0.0.0 PORT=8080 RSS_PORT=8081 DATA_DIR=/data
# Publish the admin port only on localhost or the LAN.
EXPOSE 8080 8081
ENTRYPOINT ["/moonfeed"]

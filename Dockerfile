# Packages artifacts built by `release-build` in the devenv shell (out/), so
# images ship binaries from the same toolchain as development, CI, and e2e.
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETOS TARGETARCH
COPY out/${TARGETOS}/${TARGETARCH}/moonfeed /moonfeed
COPY --chown=65532:65532 --chmod=0700 out/empty-data /data
ENV PORT=8080 DATA_DIR=/data
# One port serves the admin UI, /api, /rss and /external.
EXPOSE 8080
ENTRYPOINT ["/moonfeed"]

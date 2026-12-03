# The Docker image: the same Linux program as the downloads, on a minimal
# base with certificates (for databases reached over TLS), run as a user
# without rights. It is made from scripts/release-build.sh's output, so
# build that first:
#
#   scripts/release-build.sh 1.0.0
#   docker build -t universal-admin .
#
# Run it with a database URL that leaves the password out, so people log in:
#
#   docker run -p 8080:8080 ghcr.io/technoprodev/universal-admin --db postgres://db.example.com/shop
#
# A config file and the login key live in /data: mount a folder there
# (-v "$PWD:/data") to use your config.yaml, or set UA_SESSION_SECRET.
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETOS
ARG TARGETARCH
COPY dist/bin/${TARGETOS}_${TARGETARCH}/universal-admin /usr/local/bin/universal-admin
WORKDIR /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/universal-admin"]

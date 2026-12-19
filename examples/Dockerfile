# LeetTest image: the CLI and the reference stand, built from a repository
# checkout. The build context is examples/, with the repository root passed as
# the named context `repo` (compose does this; a manual build adds it):
#
#   docker buildx build --platform linux/amd64 -t leettest:local \
#     --build-context repo=. --load examples/
#   docker buildx build --platform linux/amd64,linux/arm64 -t leettest:local \
#     --build-context repo=. --push examples/    # both arches, needs a registry
#   docker run --rm -v "$PWD/load.yaml:/work/load.yaml:ro" \
#              -v "$PWD/out:/work/out" leettest:local -c load.yaml -plain
#
# The report goes to /work/out; mount it onto a host directory so it survives
# the container. The entrypoint is the CLI, not a shell: every leettest flag
# follows the image name.

# Base images are pinned by digest (Dependabot keeps them current).
FROM golang:1.27-alpine@sha256:5f45016684b61f62471a0fb44e9f5db16a4583df2cd2897c8e601123415c124d AS build

WORKDIR /src
COPY --from=repo go.mod go.sum ./
RUN go mod download
COPY --from=repo . .

# CGO stays off (the release build does the same), so the binary runs on a
# scratch-like alpine without libc plumbing. The version string matches what
# goreleaser stamps: pass the tag or short revision in.
ARG LEETTEST_VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w -X main.version=${LEETTEST_VERSION}" \
      -o /out/leettest ./cmd/leettest && \
    GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w" -o /out/stand ./test/stand/cmd/stand

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

# ca-certificates for TLS targets; tzdata only so timestamps read sanely.
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 10001 leettest

COPY --from=build /src/LICENSE /usr/share/doc/leettest/LICENSE
COPY --from=build /out/leettest /usr/local/bin/leettest
COPY --from=build /out/stand /usr/local/bin/stand

WORKDIR /work
# The mounted report directory must be writable by uid 10001 whoever mounts it:
# pre-create it world-writable, then drop root.
RUN mkdir -p /work/out && chown -R leettest /work && chmod 0777 /work/out
USER 10001:10001

ENTRYPOINT ["/usr/local/bin/leettest"]
CMD ["-h"]

# Build on the native runner architecture and cross-compile from there.
# Without --platform=$BUILDPLATFORM this stage runs under QEMU for arm64,
# arm/v7 and arm/v6, which is what made a release build take over an hour.
# Go cross-compiles fine and CGO is off, so emulation buys nothing.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

ARG RELEASE_VERSION="dev"
ARG GIT_COMMIT="none"
ARG BUILD_DATE="unknown"
# Extra Go build tags. Empty for every release and publish image. Only the
# e2e image build sets it (to licensetest); scripts/check-release-consistency.sh
# fails when the default or a release workflow changes that.
ARG GO_BUILD_TAGS=""

# Supplied by buildx for each requested platform.
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG SOURCE_DATE_EPOCH="0"

WORKDIR /build

# Dependencies change far less often than source, so keep them in their own
# layer. This RUN references no TARGET* args, so BuildKit runs it once and
# shares the result across all four platforms.
COPY go.mod go.sum /build/
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . /build/

# No -a: it forces a rebuild of every package including the standard library
# on every run, which makes Go's build cache useless. -installsuffix has done
# nothing since Go 1.10. -buildvcs=false keeps Go from needing git in the
# image; the version values come from ldflags anyway.
#
# This RUN does reference TARGET* args, so BuildKit runs it once per platform.
# The mounts are left at the default sharing=shared so those four runs happen
# concurrently; sharing=locked would serialize them. GOCACHE and GOMODCACHE
# are both safe for concurrent use by multiple processes.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eu; \
    : "${TARGETOS:?empty - buildx did not supply TARGETOS}"; \
    : "${TARGETARCH:?empty - buildx did not supply TARGETARCH}"; \
    export CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH}"; \
    if [ "${TARGETARCH}" = "arm" ]; then export GOARM="${TARGETVARIANT#v}"; fi; \
    go build -trimpath -buildvcs=false ${GO_BUILD_TAGS:+-tags "${GO_BUILD_TAGS}"} \
      -ldflags "-X github.com/abahmed/kwatch/internal/version.version=${RELEASE_VERSION} -X github.com/abahmed/kwatch/internal/version.gitCommitID=${GIT_COMMIT} -X github.com/abahmed/kwatch/internal/version.buildDate=${BUILD_DATE}" \
      -o kwatch ./cmd/kwatch

# The file the question box reads. A release build passes a directory with the
# checked file in place of this stage (--build-context questions=...). Any
# other build has no file, and the dashboard then shows no question box.
FROM scratch AS questions
COPY internal/question/MODEL_LICENSE /LICENSE

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
LABEL maintainer="Abdelrahman Ahmed <a.ahmed1026@gmail.com>"

# Keep the release identity in the image itself. The publish workflow supplies
# these values from the exact tag checkout, rather than from the workflow's
# default branch context.
ARG RELEASE_VERSION="dev"
ARG GIT_COMMIT="none"
ARG BUILD_DATE="unknown"
LABEL org.opencontainers.image.source="https://github.com/abahmed/kwatch" \
      org.opencontainers.image.version="${RELEASE_VERSION}" \
      org.opencontainers.image.revision="${GIT_COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.licenses="Elastic-2.0"

# The base image is pinned by digest, so it lags behind Alpine's security
# fixes until a rebuilt image is published. Upgrade its packages to the
# fixed versions so the image scan, which fails on fixed findings, passes.
RUN apk upgrade --no-cache && \
    apk add --no-cache ca-certificates && \
    adduser -D -u 1000 kwatch
COPY --from=questions / /usr/share/kwatch/
COPY --from=builder /build/kwatch /bin/kwatch
ENV KWATCH_QUESTION_MODEL=/usr/share/kwatch/question.bin
# Numeric, so runAsNonRoot can be verified without runAsUser; it matches the
# chart's runAsUser and runAsGroup.
USER 1000:1000
ENTRYPOINT ["/bin/kwatch"]

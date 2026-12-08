# syntax=docker/dockerfile:1
# Targets: aggregator, agent. Only named directories are copied, so local data and keys cannot get in.

FROM --platform=$BUILDPLATFORM node:24 AS web
WORKDIR /src
COPY web/package.json web/package-lock.json web/
RUN npm --prefix web ci
COPY web web
COPY scripts/licenses-web.sh scripts/
RUN npm --prefix web run build && sh scripts/licenses-web.sh /out/licenses

FROM --platform=$BUILDPLATFORM golang:1.27 AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY gen gen
COPY scripts/licenses-go.sh scripts/

# Apart from the aggregator, so that a server with only an agent never builds the page.
# The version changes with every commit, so the compiler keeps its cache between builds.
FROM source AS build-agent
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/Vide0Master/viy/internal/version.Version=$VERSION" \
      -o /out/ ./cmd/agent \
 && sh scripts/licenses-go.sh /out/licenses ./cmd/agent

FROM source AS build
COPY CHANGELOG.md internal/aggregator/updates/changelog/
COPY web/embed.go web/
COPY --from=web /src/web/dist web/dist
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/Vide0Master/viy/internal/version.Version=$VERSION" \
      -o /out/ ./cmd/aggregator \
 && sh scripts/licenses-go.sh /out/licenses ./cmd/aggregator \
 && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot AS aggregator
COPY LICENSE /LICENSE
COPY --from=build /out/licenses /licenses
COPY --from=web /out/licenses /licenses
COPY --from=build /out/aggregator /usr/local/bin/viy-aggregator
# A new named volume takes this ownership, so the unprivileged user can write to it.
COPY --from=build --chown=65532:65532 /out/data /data
VOLUME /data
ENTRYPOINT ["/usr/local/bin/viy-aggregator", "--data", "/data"]

FROM gcr.io/distroless/static-debian13:nonroot AS agent
COPY LICENSE /LICENSE
COPY --from=build-agent /out/licenses /licenses
COPY --from=build-agent /out/agent /usr/local/bin/viy-agent
ENTRYPOINT ["/usr/local/bin/viy-agent", "--config", "/etc/viy/agent.yaml"]

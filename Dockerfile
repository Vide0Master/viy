# syntax=docker/dockerfile:1
# Targets: aggregator, agent. Only named directories are copied, so local data and keys cannot get in.

FROM --platform=$BUILDPLATFORM node:24 AS web
WORKDIR /src
COPY web/package.json web/package-lock.json web/
RUN npm --prefix web ci
COPY web web
COPY scripts scripts
RUN npm --prefix web run build && sh scripts/licenses-web.sh /out/licenses

FROM --platform=$BUILDPLATFORM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd cmd
COPY internal internal
COPY CHANGELOG.md internal/aggregator/updates/changelog/
COPY gen gen
COPY scripts scripts
COPY web/embed.go web/
COPY --from=web /src/web/dist web/dist
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/Vide0Master/viy/internal/version.Version=$VERSION" \
      -o /out/ ./cmd/aggregator ./cmd/agent \
 && sh scripts/licenses-go.sh /out/licenses \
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
COPY --from=build /out/licenses /licenses
COPY --from=build /out/agent /usr/local/bin/viy-agent
ENTRYPOINT ["/usr/local/bin/viy-agent", "--config", "/etc/viy/agent.yaml"]

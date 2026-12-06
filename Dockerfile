FROM alpine:3.23 AS tunnel-download
ARG TARGETARCH
RUN apk add --no-cache ca-certificates curl unzip
WORKDIR /download
RUN case "$TARGETARCH" in \
      amd64) sha=6705617905a007c3985e97833d809d451777ad6288d64d5fcbc08295db644f60 ;; \
      arm64) sha=cc2a577822ff9496ceca7e4e1d414f6e217f4a3bbd3e2e0a10773b5656f21661 ;; \
      *) echo 'Unsupported architecture' >&2; exit 1 ;; \
    esac && \
    curl -fsSL --retry 3 "https://github.com/openai/tunnel-client/releases/download/v0.0.22/tunnel-client-v0.0.22-linux-${TARGETARCH}.zip" -o client.zip && \
    echo "$sha  client.zip" | sha256sum -c - && unzip client.zip

FROM --platform=$BUILDPLATFORM golang:1.26.5-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags='-s -w' -o /fitness-mcp ./cmd/fitness-mcp

FROM alpine:3.23 AS runtime
RUN apk add --no-cache ca-certificates && addgroup -g 1000 fitness && adduser -D -u 1000 -G fitness fitness && mkdir /data && chown fitness:fitness /data
COPY --from=build /fitness-mcp /usr/local/bin/fitness-mcp
USER fitness
ENV FITNESS_DATA_DIR=/data

FROM runtime AS tunnel
USER root
RUN apk add --no-cache curl tini
COPY --from=tunnel-download /download/tunnel-client /usr/local/bin/tunnel-client
COPY --from=tunnel-download /download/LICENSE /download/NOTICE /usr/share/doc/tunnel-client/
COPY --chmod=755 scripts/tunnel-entrypoint.sh /app/tunnel-entrypoint.sh
USER fitness
ENTRYPOINT ["/sbin/tini", "-g", "--", "/app/tunnel-entrypoint.sh"]
CMD ["tunnel"]

FROM runtime AS stdio
ENTRYPOINT ["fitness-mcp"]

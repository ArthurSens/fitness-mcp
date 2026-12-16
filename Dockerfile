FROM alpine:3.23 AS tunnel-download
ARG TARGETARCH
RUN apk add --no-cache ca-certificates curl unzip
WORKDIR /download
RUN case "$TARGETARCH" in \
      amd64) sha=efec9415c4a565f569d93cb535782428bf53d0ec9566afbb80a352e8525c192f ;; \
      arm64) sha=eb2613d8d6dbcfdb6ed1babf9e7cedb031a4294e9ebddeead74b59621a06787a ;; \
      *) echo 'Unsupported architecture' >&2; exit 1 ;; \
    esac && \
    curl -fsSL --retry 3 "https://github.com/openai/tunnel-client/releases/download/v0.0.23/tunnel-client-v0.0.23-linux-${TARGETARCH}.zip" -o client.zip && \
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

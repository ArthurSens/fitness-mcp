FROM golang:1.26.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /fitness-mcp ./cmd/fitness-mcp

FROM alpine:3.23 AS stdio
RUN apk add --no-cache ca-certificates && addgroup -g 1000 fitness && adduser -D -u 1000 -G fitness fitness && mkdir /data && chown fitness:fitness /data
COPY --from=build /fitness-mcp /usr/local/bin/fitness-mcp
USER fitness
ENV FITNESS_DATA_DIR=/data
ENTRYPOINT ["fitness-mcp"]

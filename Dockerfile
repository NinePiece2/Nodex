FROM golang:1.25-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/adapter ./cmd/adapter

FROM alpine:3.22
RUN addgroup -S -g 65532 adapter && adduser -S -D -H -u 65532 -G adapter adapter \
    && mkdir -p /data \
    && chown adapter:adapter /data
COPY --from=build /out/adapter /usr/local/bin/adapter
USER 65532:65532
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/adapter"]

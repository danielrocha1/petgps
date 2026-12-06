# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/petgps ./cmd/petgps

FROM alpine:3.22
RUN apk add --no-cache ca-certificates wget && adduser -D -H -u 10001 petgps && mkdir -p /data/uploads && chown petgps /data/uploads
COPY --from=build /out/petgps /usr/local/bin/petgps
USER petgps
ENV HTTP_ADDR=:8080 STORAGE_LOCAL_DIR=/data/uploads TRUST_PROXY=true
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 CMD wget -qO- http://127.0.0.1:8080/readyz || exit 1
ENTRYPOINT ["petgps"]
CMD ["serve"]

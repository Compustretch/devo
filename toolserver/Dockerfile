ARG GRAFANA_MCP_VERSION=2.3.0
FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . ./
ARG TOOLSERVER_VERSION=dev
RUN mkdir -p /out \
    && go test ./... \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.serverVersion=${TOOLSERVER_VERSION}" -o /out/toolserver .

FROM grafana/mcp-grafana:${GRAFANA_MCP_VERSION}

LABEL org.opencontainers.image.source="https://github.com/Compustretch/devo"

COPY --from=builder /out/toolserver /usr/local/bin/toolserver

ENV TOOLSERVER_ADDR=0.0.0.0:8000 \
    TOOLSERVER_HEALTH_URL=http://127.0.0.1:8000/healthz

EXPOSE 8000

HEALTHCHECK --interval=10s --timeout=3s --start-period=15s --retries=12 \
    CMD ["/usr/local/bin/toolserver", "healthcheck"]

ENTRYPOINT ["/usr/local/bin/toolserver"]

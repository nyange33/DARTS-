FROM golang:1.22-bookworm AS build

ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -tags production -o /out/darts ./cmd/darts

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl util-linux \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 8741 darts \
    && useradd --system --uid 8741 --gid 8741 --home-dir /data --no-create-home --shell /usr/sbin/nologin darts \
    && mkdir -p /data/uploads \
    && chown -R darts:darts /data
COPY --from=build --chown=darts:darts /out/darts /usr/local/bin/darts
COPY deploy/entrypoint.sh /entrypoint.sh
RUN sed -i 's/\r$//' /entrypoint.sh && chmod 755 /entrypoint.sh
ENV DARTS_ENV=production \
    ADDR=0.0.0.0:8741 \
    DATA_DIR=/data
WORKDIR /data
EXPOSE 8741
USER darts
ENTRYPOINT ["/entrypoint.sh"]

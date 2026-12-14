FROM golang:1.22-bookworm AS build

ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -tags production -o /out/darts ./cmd/darts

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/darts /usr/local/bin/darts
ENV DARTS_ENV=production \
    ADDR=0.0.0.0:8741 \
    DATA_DIR=/data
WORKDIR /data
EXPOSE 8741
ENTRYPOINT ["darts"]

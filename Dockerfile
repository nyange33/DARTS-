FROM ubuntu:24.04 AS build

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates golang-1.22 gcc libc6-dev pkg-config \
        libgtk-3-dev libwebkit2gtk-4.1-dev \
    && rm -rf /var/lib/apt/lists/*

ENV PATH=/usr/lib/go-1.22/bin:${PATH}
ENV GOTOOLCHAIN=local
ENV CGO_ENABLED=1

WORKDIR /src
COPY go.mod go.sum ./
COPY desktop/go.mod desktop/go.sum ./desktop/
COPY internal ./internal
COPY desktop ./desktop
RUN cd desktop && go build -tags 'production,webkit2_41' -o /out/potok .

FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates libgtk-3-0 libwebkit2gtk-4.1-0 libgl1 libegl1 \
        xvfb x11vnc novnc websockify x11-utils \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/potok /usr/local/bin/potok
COPY docker/entrypoint.sh /entrypoint.sh
RUN sed -i 's/\r$//' /entrypoint.sh && chmod +x /entrypoint.sh
ENV ADDR=0.0.0.0:8741
ENV DATA_DIR=/data
ENV GDK_BACKEND=x11
EXPOSE 8741
ENTRYPOINT ["/bin/sh", "/entrypoint.sh"]

# ---------- 阶段 1: 编译 Go 后端 ----------
FROM golang:1.22-bookworm AS gobuilder
WORKDIR /src
COPY backend-go/ .
ENV GOFLAGS=-mod=mod \
    CGO_ENABLED=0
RUN go build -ldflags="-s -w" -o /out/mosquitto-webui .

# ---------- 阶段 2: 编译 mosquitto 2.1.4 ----------
FROM debian:bookworm-slim AS mosqbuilder
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential cmake libssl-dev libc-ares-dev uuid-dev pkg-config \
    libsystemd-dev libcjson-dev libsqlite3-dev xsltproc docbook-xsl \
    && rm -rf /var/lib/apt/lists/*
COPY build/compile-mosquitto.sh /tmp/
RUN chmod +x /tmp/compile-mosquitto.sh && /tmp/compile-mosquitto.sh

# ---------- 阶段 3: 运行层 ----------
FROM debian:bookworm-slim

LABEL maintainer="agoraflux <29398217@qq.com>"
LABEL description="Mosquitto MQTT Broker + 中文 Web UI 控制端（纯 Go 后端）"

# 运行时动态库（编译产物依赖）
RUN apt-get update && apt-get install -y --no-install-recommends \
    libssl3 libcares2 libcjson1 libsqlite3-1 ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Go 后端为自包含布局：mosquitto、mosquitto.conf、webui/、data/ 均与二进制同目录
COPY --from=mosqbuilder /usr/local/sbin/mosquitto /opt/mosquitto/mosquitto
COPY --from=mosqbuilder /usr/local/bin/mosquitto_passwd /opt/mosquitto/mosquitto_passwd
COPY --from=gobuilder /out/mosquitto-webui /opt/mosquitto/mosquitto-webui
COPY webui/ /opt/mosquitto/webui/

WORKDIR /opt/mosquitto

EXPOSE 1883 8883 8080 8081

COPY docker-entrypoint.sh /docker-entrypoint.sh
RUN chmod +x /docker-entrypoint.sh

ENTRYPOINT ["/docker-entrypoint.sh"]

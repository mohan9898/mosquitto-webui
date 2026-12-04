FROM debian:bookworm-slim

LABEL maintainer="agoraflux <29398217@qq.com>"
LABEL description="Mosquitto MQTT Broker + 中文 Web UI 控制端"

# 安装编译依赖
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    libssl-dev \
    libc-ares-dev \
    uuid-dev \
    libwebsockets-dev \
    libuv1-dev \
    pkg-config \
    python3 \
    python3-pip \
    && rm -rf /var/lib/apt/lists/*

# 复制编译脚本并执行
COPY build/compile-mosquitto.sh /tmp/
RUN chmod +x /tmp/compile-mosquitto.sh && /tmp/compile-mosquitto.sh

# 复制 Web UI
COPY webui/ /var/www/mosquitto-webui/
COPY backend/ /app/backend/

# 安装 Python 依赖
RUN pip3 install --no-cache-dir flask flask-cors paho-mqtt websocket-client

# 暴露端口
EXPOSE 1883 8080 8081

# 启动脚本
COPY docker-entrypoint.sh /docker-entrypoint.sh
RUN chmod +x /docker-entrypoint.sh

ENTRYPOINT ["/docker-entrypoint.sh"]

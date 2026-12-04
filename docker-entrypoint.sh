#!/bin/bash
set -e

# 启动 Mosquitto
echo "启动 Mosquitto MQTT Broker..."
mosquitto -c /etc/mosquitto/mosquitto.conf &
MOSQUITTO_PID=$!

# 启动 Web UI 后端
echo "启动 Web UI 服务..."
python3 /app/backend/server.py &
WEBUI_PID=$!

# 等待进程
wait -n $MOSQUITTO_PID $WEBUI_PID

#!/bin/bash
set -e

# 启动 Mosquitto
echo "启动 Mosquitto MQTT Broker..."
mosquitto -c /opt/mosquitto/etc/mosquitto.conf &
MOSQUITTO_PID=$!

# 启动 Web UI 后端
echo "启动 Web UI 服务..."
python3 /opt/mosquitto/share/mosquitto-webui/server.py &
WEBUI_PID=$!

# 等待进程
wait -n $MOSQUITTO_PID $WEBUI_PID

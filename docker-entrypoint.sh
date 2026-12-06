#!/bin/bash
set -e

# 纯 Go 后端：自动拉起并管理 mosquitto（conf/webui/data 均在 /opt/mosquitto 自包含布局下）
echo "启动 Mosquitto Web UI（Go 后端，自动管理 broker）..."
exec /opt/mosquitto/mosquitto-webui

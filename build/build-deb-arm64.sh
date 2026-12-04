#!/bin/bash
# Arm64 .deb build script (runs inside arm64 Docker container)
set -e
apt-get update
apt-get install -y build-essential cmake libssl-dev curl \
  libc-ares-dev uuid-dev pkg-config libsystemd-dev \
  libcjson-dev xsltproc docbook-xsl python3-pip sudo libsqlite3-dev

chmod +x build/compile-mosquitto.sh
sudo ./build/compile-mosquitto.sh

chmod +x packaging/build-deb.sh
packaging/build-deb.sh

# Copy .deb to workspace
cp /tmp/mosquitto-webui_*.deb /workspace/

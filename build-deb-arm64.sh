#!/bin/bash
# Arm64 .deb build script (runs inside arm64 Docker container)
set -e

# 1. Install dependencies
apt-get update
apt-get install -y build-essential cmake libssl-dev \
  libc-ares-dev uuid-dev pkg-config libsystemd-dev \
  libcjson-dev xsltproc docbook-xsl golang-go \
  curl libsqlite3-dev

# 2. Compile Mosquitto (installs to /usr/local)
chmod +x build/compile-mosquitto.sh
./build/compile-mosquitto.sh

# 3. Compile Go backend (cross-compile for arm64)
mkdir -p /tmp/mosquitto-bin/stage
cd /workspace/backend-go
export GOFLAGS=-mod=mod
export GOPATH=/tmp/gopath
export GOCACHE=/tmp/gocache
export GOOS=linux
export GOARCH=arm64
go mod download
CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/mosquitto-bin/stage/mosquitto-webui .

# 4. Build .deb
cd /workspace
chmod +x packaging/build-deb.sh
packaging/build-deb.sh

# 5. Copy .deb to workspace
cp /tmp/mosquitto-webui_*.deb /workspace/

# 6. Verify
echo "=== Verification ==="
ls -la /workspace/mosquitto-webui_*.deb
echo "=== Build complete ==="

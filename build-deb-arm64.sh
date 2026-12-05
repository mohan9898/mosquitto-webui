#!/bin/bash
# Arm64 .deb build script (runs natively on ubuntu-24.04-arm)
set -e

# 1. Install dependencies
sudo apt-get update
sudo apt-get install -y build-essential cmake libssl-dev \
  libc-ares-dev uuid-dev pkg-config libsystemd-dev \
  libcjson-dev xsltproc docbook-xsl golang-go \
  curl libsqlite3-dev

# 2. Compile Mosquitto (installs to /usr/local)
chmod +x build/compile-mosquitto.sh
sudo ./build/compile-mosquitto.sh

# 3. Compile Go backend (native arm64, no cross-compile needed)
mkdir -p /tmp/mosquitto-bin/stage
cd backend-go
export GOFLAGS=-mod=mod
export GOPATH=/tmp/gopath
export GOCACHE=/tmp/gocache
go mod download
CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/mosquitto-bin/stage/mosquitto-webui .

# 4. Build .deb
cd ..
chmod +x packaging/build-deb.sh
packaging/build-deb.sh

# 5. Copy .deb to workspace
cp /tmp/mosquitto-webui_*.deb ./

# 6. Verify
echo "=== Verification ==="
ls -la mosquitto-webui_*.deb
echo "=== Build complete ==="

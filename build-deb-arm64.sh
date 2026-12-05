#!/bin/bash
# Arm64 .deb build script (runs inside arm64 Docker container)
set -e
apt-get update
apt-get install -y build-essential cmake libssl-dev \
  libc-ares-dev uuid-dev pkg-config libsystemd-dev \
  libcjson-dev xsltproc docbook-xsl golang-go

chmod +x build/compile-mosquitto.sh
sudo ./build/compile-mosquitto.sh

# Compile Go backend
cd /workspace/backend-go
export GOFLAGS=-mod=mod
export GOPATH=/tmp/gopath
export GOCACHE=/tmp/gocache
export GOOS=linux
export GOARCH=arm64
go mod download
CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/mosquitto-bin/stage/mosquitto-webui .

# Build .deb
chmod +x packaging/build-deb.sh
packaging/build-deb.sh

# Copy .deb to workspace
cp /tmp/mosquitto-webui_*.deb /workspace/

#!/bin/bash
# Arm64 binary build script (runs natively on ubuntu-24.04-arm)
set -e
WORKSPACE="$(pwd)"
sudo apt-get update
sudo apt-get install -y build-essential cmake libssl-dev \
  libc-ares-dev uuid-dev pkg-config libsystemd-dev \
  libcjson-dev xsltproc docbook-xsl golang-go \
  curl libsqlite3-dev

mkdir -p /tmp/mosquitto-bin/stage
cd /tmp/mosquitto-bin
curl -fsSL "https://mosquitto.org/files/source/mosquitto-2.1.4.tar.gz" -o mosquitto.tar.gz
tar xzf mosquitto.tar.gz
cd mosquitto-2.1.4
mkdir build && cd build
cmake .. \
  -DCMAKE_INSTALL_PREFIX=/tmp/mosquitto-bin/stage \
  -DWITH_TLS=ON \
  -DWITH_SRV=ON \
  -DWITH_WEBSOCKETS=ON \
  -DWITH_WEBSOCKETS_BUILTIN=ON \
  -DWITH_PERSISTENCE=ON \
  -DWITH_PLUGIN_PERSIST_SQLITE=ON \
  -DWITH_SYSTEMD=OFF \
  -DINC_BRIDGE_SUPPORT=ON \
  -DWITH_CTRL_SHELL=OFF \
  -DWITH_STATIC_LIBRARIES=OFF \
  -DWITH_LTO=OFF \
  -DWITH_TESTS=OFF \
  -DWITH_HTTP_API=OFF
make -j"$(nproc)"
make install

STAGE=/tmp/mosquitto-bin/stage
mkdir -p "${STAGE}/webui"
cp -r "${WORKSPACE}/webui/"* "${STAGE}/webui/"

# Compile Go backend (native arm64, no cross-compile needed)
cd "${WORKSPACE}/backend-go"
export GOFLAGS=-mod=mod
export GOPATH=/tmp/gopath
export GOCACHE=/tmp/gocache
go mod download
CGO_ENABLED=0 go build -ldflags="-s -w" -o "${STAGE}/mosquitto-webui" .

cd "${STAGE}"

cp "${STAGE}/sbin/mosquitto" "${STAGE}/mosquitto"

# 用户管理/密码写入依赖 mosquitto_passwd，cmake 安装在 stage/bin，复制到与后端同目录
cp "${STAGE}/bin/mosquitto_passwd" "${STAGE}/mosquitto_passwd"

# Bundle shared libraries that mosquitto depends on
# 注意：glibc 核心库（libc/libm/ld-linux 等）绝不能打包分发——
# 它们必须与本机 ld.so 和内核匹配，否则 mosquitto 启动即报
# "symbol lookup error: ... GLIBC_PRIVATE"。只打包第三方库。
mkdir -p "${STAGE}/libs"
ldd "${STAGE}/mosquitto" | grep "=> /" | awk '{print $3}' | while read lib; do
  base="$(basename "$lib")"
  case "$base" in
    libc.so*|libm.so*|libpthread*|libdl*|librt*|libresolv*|libnsl*|libnss_*|\
    libutil*|libanl*|libcrypt*|libmvec*|ld-linux*|libBrokenLocale*|libmemusage*|libpcprofile*)
      continue ;;
  esac
  cp -L "$lib" "${STAGE}/libs/" 2>/dev/null || true
done

# Package as .tar.gz (no launcher.sh - Go backend handles startup)
tar czf "${WORKSPACE}/mosquitto-webui_arm64.tar.gz" -C "${STAGE}" mosquitto mosquitto_passwd webui/ mosquitto-webui libs/

# Verify
echo "=== Verification ==="
ls -la "${WORKSPACE}/mosquitto-webui_arm64.tar.gz"
echo "=== Build complete ==="

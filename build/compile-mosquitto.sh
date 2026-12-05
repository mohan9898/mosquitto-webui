#!/bin/bash
# ============================================================
# Mosquitto MQTT Broker 自编译脚本 (全功能版)
# 支持: TLS/SSL, WebSocket, 持久化, ACL, 桥接, 动态安全, etc.
# ============================================================
set -e

VERSION="2.1.4"
WORKDIR="/tmp/mosquitto-build"
INSTALL_PREFIX="/usr/local"

echo "=========================================="
echo " Mosquitto ${VERSION} 全功能编译"
echo "=========================================="

# 1. 安装依赖
echo "[1/7] 安装编译依赖..."
apt-get update -qq
apt-get install -y -qq build-essential cmake libssl-dev \
  libc-ares-dev uuid-dev pkg-config libsystemd-dev \
  libcjson-dev xsltproc docbook-xsl \
  curl libsqlite3-dev

# 2. 下载源码
echo "[2/7] 下载源码..."
rm -rf "${WORKDIR}"
mkdir -p "${WORKDIR}"
cd "${WORKDIR}"
curl -fsSL "https://mosquitto.org/files/source/mosquitto-${VERSION}.tar.gz" -o mosquitto.tar.gz
tar xzf mosquitto.tar.gz
cd "mosquitto-${VERSION}"

# 3. 配置编译选项 (全功能 - CMake)
echo "[3/7] 配置编译选项..."
mkdir build && cd build
cmake .. \
  -DCMAKE_INSTALL_PREFIX="${INSTALL_PREFIX}" \
  -DWITH_TLS=ON \
  -DWITH_SRV=ON \
  -DWITH_WEBSOCKETS=ON \
  -DWITH_WEBSOCKETS_BUILTIN=ON \
  -DWITH_PERSISTENCE=ON \
  -DWITH_PLUGIN_PERSIST_SQLITE=ON \
  -DWITH_SYSTEMD=ON \
  -DINC_BRIDGE_SUPPORT=ON \
  -DWITH_CTRL_SHELL=OFF \
  -DWITH_STATIC_LIBRARIES=OFF \
  -DWITH_LTO=OFF \
  -DWITH_TESTS=OFF \
  -DWITH_HTTP_API=OFF

# 4. 编译
echo "[4/7] 编译中..."
make -j"$(nproc)"

# 5. 安装
echo "[5/7] 安装到系统..."
make install

# 6. 安装配置文件
echo "[6/7] 安装配置文件..."
mkdir -p /etc/mosquitto
cp "${WORKDIR}/mosquitto-${VERSION}/mosquitto.conf" /etc/mosquitto/mosquitto.conf
cp "${WORKDIR}/mosquitto-${VERSION}/aclfile.example" /etc/mosquitto/aclfile.example 2>/dev/null || true

# 7. 创建系统服务
echo "[7/7] 创建 systemd 服务..."
cat > /etc/systemd/system/mosquitto.service << EOF
[Unit]
Description=Mosquitto MQTT Broker
After=network.target

[Service]
Type=notify
ExecStart=${INSTALL_PREFIX}/sbin/mosquitto -c /etc/mosquitto/mosquitto.conf
Restart=always
RestartSec=5
User=mosquitto
Group=mosquitto

[Install]
WantedBy=multi-user.target
EOF

# 创建 mosquitto 用户
if ! id -u mosquitto &>/dev/null; then
  useradd -r -s /sbin/nologin mosquitto 2>/dev/null || true
fi
chown -R mosquitto:mosquitto /etc/mosquitto 2>/dev/null || true

systemctl daemon-reload 2>/dev/null || true
systemctl enable mosquitto 2>/dev/null || true

echo ""
echo "=========================================="
echo " 编译安装完成!"
echo " 配置文件: /etc/mosquitto/mosquitto.conf"
echo " 二进制:   ${INSTALL_PREFIX}/sbin/mosquitto"
echo "=========================================="

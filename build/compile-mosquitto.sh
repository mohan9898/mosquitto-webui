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
apt-get install -y -qq build-essential libssl-dev libc-ares-dev uuid-dev libwebsockets-dev libuv1-dev pkg-config

# 2. 下载源码
echo "[2/7] 下载源码..."
rm -rf "${WORKDIR}"
mkdir -p "${WORKDIR}"
cd "${WORKDIR}"

echo "  下载中..."
curl -fsSL "https://mosquitto.org/files/source/mosquitto-${VERSION}.tar.gz" -o mosquitto.tar.gz
echo "  下载完成，文件大小: $(du -h mosquitto.tar.gz | cut -f1)"

echo "  解压中..."
tar xzf mosquitto.tar.gz
echo "  解压完成，目录内容:"
ls -la

# 找到解压后的目录
SRCDIR=$(ls -d mosquitto-${VERSION} 2>/dev/null || ls -d mosquitto-* 2>/dev/null | head -1)
if [ -z "${SRCDIR}" ]; then
  echo "ERROR: 找不到解压后的源码目录!"
  exit 1
fi
echo "  源码目录: ${SRCDIR}"

cd "${SRCDIR}"

# 验证 configure 存在
if [ ! -f "./configure" ]; then
  echo "ERROR: configure 脚本不存在于 ${SRCDIR}/"
  echo "目录内容:"
  ls -la
  exit 1
fi

# 3. 配置编译选项 (全功能)
echo "[3/7] 配置编译选项..."
./configure \
  --prefix="${INSTALL_PREFIX}" \
  --with-sys-tls \
  --with-sys-tls-malloc \
  --with-sasl \
  --with-ldns \
  --with-websockets \
  --with-libc-ares \
  --with-libuuid \
  --enable-shared \
  --enable-static \
  --enable-plugins \
  --with-docs=no

# 4. 编译
echo "[4/7] 编译中..."
make -j"$(nproc)"

# 5. 安装
echo "[5/7] 安装到系统..."
make install

# 6. 安装配置文件
echo "[6/7] 安装配置文件..."
mkdir -p /etc/mosquitto
cp "mosquitto.conf" /etc/mosquitto/mosquitto.conf
cp "aclfile.example" /etc/mosquitto/aclfile.example 2>/dev/null || true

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
  useradd -r -s /sbin/nologin mosquitto
fi
chown -R mosquitto:mosquitto /etc/mosquitto

systemctl daemon-reload
systemctl enable mosquitto

echo ""
echo "=========================================="
echo " 编译安装完成!"
echo " 配置文件: /etc/mosquitto/mosquitto.conf"
echo " 二进制:   ${INSTALL_PREFIX}/sbin/mosquitto"
echo "=========================================="

#!/bin/bash
# ============================================================
# Mosquitto MQTT Broker 自编译脚本 (全功能版) - CMake
# 支持: TLS/SSL, WebSocket, 持久化, ACL, 桥接, 动态安全, etc.
# ============================================================
set -e

VERSION="2.1.4"
WORKDIR="/tmp/mosquitto-build"
INSTALL_PREFIX="/opt/mosquitto"

echo "=========================================="
echo " Mosquitto ${VERSION} 全功能编译 (CMake)"
echo "=========================================="

# 1. 安装依赖
echo "[1/7] 安装编译依赖..."
apt-get update -qq
apt-get install -y -qq build-essential cmake libssl-dev libc-ares-dev uuid-dev pkg-config libsystemd-dev libcjson-dev xsltproc docbook-xsl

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

# 找到解压后的目录
SRCDIR=$(ls -d mosquitto-${VERSION} 2>/dev/null || ls -d mosquitto-* 2>/dev/null | head -1)
if [ -z "${SRCDIR}" ]; then
  echo "ERROR: 找不到解压后的源码目录!"
  exit 1
fi
echo "  源码目录: ${SRCDIR}"

# 验证 CMakeLists.txt 存在
if [ ! -f "${SRCDIR}/CMakeLists.txt" ]; then
  echo "ERROR: CMakeLists.txt 不存在于 ${SRCDIR}/"
  echo "目录内容:"
  ls -la "${SRCDIR}/"
  exit 1
fi

# 3. CMake 配置 (全功能)
echo "[3/7] CMake 配置..."
mkdir -p "${WORKDIR}/build"
cd "${WORKDIR}/build"
cmake "${WORKDIR}/${SRCDIR}" \
  -DCMAKE_INSTALL_PREFIX="${INSTALL_PREFIX}" \
  -DCMAKE_INSTALL_SYSCONFDIR=/opt/mosquitto/etc \
  -DWITH_TLS=ON \
  -DWITH_SRV=ON \
  -DWITH_WEBSOCKETS=ON \
  -DWITH_WEBSOCKETS_BUILTIN=ON \
  -DWITH_PERSISTENCE=ON \
  -DWITH_PLUGIN_PERSIST_SQLITE=ON \
  -DWITH_SYSTEMD=ON \
  -DINC_BRIDGE_SUPPORT=ON \
  -DWITH_CTRL_SHELL=ON \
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
mkdir -p /opt/mosquitto/etc/certs

# 生成自签名 TLS 证书
openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
    -keyout /opt/mosquitto/etc/certs/server.key \
    -out /opt/mosquitto/etc/certs/server.crt \
    -subj "/CN=mosquitto-webui" 2>/dev/null
chmod 600 /opt/mosquitto/etc/certs/server.key
chmod 644 /opt/mosquitto/etc/certs/server.crt

cat > /opt/mosquitto/etc/mosquitto.conf << 'CONF'
# Mosquitto 配置文件
pid_file /opt/mosquitto/var/run/mosquitto/mosquitto.pid
persistence true
persistence_location /opt/mosquitto/var/lib/mosquitto/

# MQTT 明文端口
listener 1883
allow_anonymous true

# MQTT over TLS 端口
listener 8883
protocol mqtt
certfile /opt/mosquitto/etc/certs/server.crt
keyfile /opt/mosquitto/etc/certs/server.key
tls_version tlsv1.2
allow_anonymous true

# WebSocket 端口
listener 8080
protocol websockets
allow_anonymous true

# 日志
log_dest file /opt/mosquitto/var/log/mosquitto/mosquitto.log
log_dest stdout
CONF
cp "${WORKDIR}/${SRCDIR}/aclfile.example" /opt/mosquitto/etc/aclfile.example 2>/dev/null || true

# 7. 创建系统服务
echo "[7/7] 创建 systemd 服务..."
cat > /etc/systemd/system/mosquitto.service << EOF
[Unit]
Description=Mosquitto MQTT Broker
After=network.target

[Service]
Type=notify
ExecStart=${INSTALL_PREFIX}/sbin/mosquitto -c /opt/mosquitto/etc/mosquitto.conf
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
chown -R mosquitto:mosquitto /opt/mosquitto/etc

# Only run systemctl if available (not in Docker container)
if command -v systemctl &>/dev/null; then
    systemctl daemon-reload
    systemctl enable mosquitto
fi

echo ""
echo "=========================================="
echo " 编译安装完成!"
echo " 配置文件: /opt/mosquitto/etc/mosquitto.conf"
echo " 二进制:   ${INSTALL_PREFIX}/sbin/mosquitto"
echo "=========================================="

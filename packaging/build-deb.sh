#!/bin/bash
# ============================================================
# .deb 打包脚本
# 将 mosquitto + Web UI + SQLite 打包为 .deb 安装包
# ============================================================
set -e

VERSION="2.1.4"
WEBUI_VERSION="1.1.0"
BUILD_DIR="/tmp/mosquitto-deb"
PKG_NAME="mosquitto-webui"
PKG_VERSION="${VERSION}-${WEBUI_VERSION}"
ARCH=$(dpkg --print-architecture)
OPT_BASE="/opt/mosquitto"

echo "=========================================="
echo " 打包 ${PKG_NAME} ${PKG_VERSION} (${ARCH})"
echo "=========================================="

# 清理
rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/sbin"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/share/mosquitto-webui"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/etc"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/var/log/mosquitto"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/var/lib/mosquitto"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/var/lib/mosquitto-webui"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/var/run/mosquitto"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system"

# 1. 复制 mosquitto 二进制
echo "[1/8] 复制 mosquitto 二进制..."
cp ${OPT_BASE}/sbin/mosquitto \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/sbin/mosquitto"
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/sbin/mosquitto"

# 2. 复制 Web UI 静态文件
echo "[2/8] 复制 Web UI 文件..."
cp -r webui/* \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/share/mosquitto-webui/"

# 3. 复制后端服务
echo "[3/8] 复制后端服务..."
cp backend/server.py \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/share/mosquitto-webui/server.py"
cp backend/requirements.txt \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/share/mosquitto-webui/requirements.txt"

# 4. 配置文件
echo "[4/8] 配置文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}${OPT_BASE}/etc/mosquitto.conf" << 'EOF'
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
EOF

# 5. systemd 服务文件
echo "[5/8] systemd 服务文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system/mosquitto.service" << EOF
[Unit]
Description=Mosquitto MQTT Broker
After=network.target

[Service]
Type=notify
ExecStart=${OPT_BASE}/sbin/mosquitto -c ${OPT_BASE}/etc/mosquitto.conf
Restart=always
RestartSec=5
User=mosquitto
Group=mosquitto

[Install]
WantedBy=multi-user.target
EOF

cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system/mosquitto-webui.service" << EOF
[Unit]
Description=Mosquitto Web UI 控制端
After=mosquitto.service
Requires=mosquitto.service

[Service]
Type=simple
ExecStart=/usr/bin/python3 ${OPT_BASE}/share/mosquitto-webui/server.py
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# 6. DEBIAN 控制文件
echo "[6/8] 打包控制文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/control" << EOF
Package: ${PKG_NAME}
Version: ${PKG_VERSION}
Section: net
Priority: optional
Architecture: ${ARCH}
Depends: python3, python3-pip, mosquitto (>= 2.0)
Maintainer: agoraflux <29398217@qq.com>
Description: Mosquitto MQTT Broker + 中文 Web UI 控制端
 Mosquitto MQTT Broker 自编译全功能版，附带中文 Web UI 控制面板。
 支持: TLS/SSL, WebSocket, 持久化, ACL, 桥接, 动态安全, SQLite 数据库, 登录认证。
EOF

# 7. postinst
echo "[7/8] postinst..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/postinst" << 'EOF'
#!/bin/bash
set -e

# 创建用户
if ! id -u mosquitto &>/dev/null; then
    useradd -r -s /sbin/nologin mosquitto
fi

# 创建目录
mkdir -p /opt/mosquitto/var/run/mosquitto
mkdir -p /opt/mosquitto/var/log/mosquitto
mkdir -p /opt/mosquitto/var/lib/mosquitto
mkdir -p /opt/mosquitto/var/lib/mosquitto-webui
chown -R mosquitto:mosquitto /opt/mosquitto/var/run/mosquitto /opt/mosquitto/var/log/mosquitto /opt/mosquitto/var/lib/mosquitto
chown -R mosquitto:mosquitto /opt/mosquitto/var/lib/mosquitto-webui
chown -R mosquitto:mosquitto /opt/mosquitto/etc

# 生成自签名 TLS 证书
if [ ! -f /opt/mosquitto/etc/certs/server.crt ]; then
    mkdir -p /opt/mosquitto/etc/certs
    openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
        -keyout /opt/mosquitto/etc/certs/server.key \
        -out /opt/mosquitto/etc/certs/server.crt \
        -subj "/CN=mosquitto-webui" 2>/dev/null
    chown -R mosquitto:mosquitto /opt/mosquitto/etc/certs
    chmod 600 /opt/mosquitto/etc/certs/server.key
    chmod 644 /opt/mosquitto/etc/certs/server.crt
    echo "TLS 证书已生成: /opt/mosquitto/etc/certs/"
fi

# 安装 Python 依赖
pip3 install -r /opt/mosquitto/share/mosquitto-webui/requirements.txt 2>/dev/null || true

# 初始化 SQLite 数据库
python3 -c "
import sys
sys.path.insert(0, '/opt/mosquitto/share/mosquitto-webui')
import server
server.init_db()
" 2>/dev/null || true

# 启用服务
systemctl daemon-reload
systemctl enable mosquitto.service
systemctl enable mosquitto-webui.service

# 启动服务
systemctl start mosquitto.service
systemctl start mosquitto-webui.service

echo "=========================================="
echo " Mosquitto Web UI 安装完成!"
echo " MQTT 端口: 1883"
echo " WebSocket: 8080"
echo " Web UI:    http://localhost:8081"
echo " 默认账号: admin / admin123"
echo "=========================================="
EOF
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/postinst"

cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/prerm" << 'EOF'
#!/bin/bash
set -e
systemctl stop mosquitto-webui.service
systemctl stop mosquitto.service
EOF
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/prerm"

# 构建 .deb
echo "[8/8] 构建 .deb 包..."
cd "${BUILD_DIR}"
dpkg-deb --build "${PKG_NAME}-${PKG_VERSION}" "../${PKG_NAME}_${PKG_VERSION}_${ARCH}.deb"

echo ""
echo "=========================================="
echo " .deb 打包完成!"
echo " 文件: ${BUILD_DIR}/../${PKG_NAME}_${PKG_VERSION}_${ARCH}.deb"
echo " 安装路径: ${OPT_BASE}/"
echo "=========================================="

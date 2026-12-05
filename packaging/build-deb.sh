#!/bin/bash
# ============================================================
# .deb 打包脚本
# 将 mosquitto + Web UI + Go 后端打包为 .deb 安装包
# ============================================================
set -e

VERSION="2.1.4"
WEBUI_VERSION="1.1.0"
BUILD_DIR="/tmp/mosquitto-deb"
PKG_NAME="mosquitto-webui"
PKG_VERSION="${VERSION}-${WEBUI_VERSION}"
ARCH=$(dpkg --print-architecture)

echo "=========================================="
echo " 打包 ${PKG_NAME} ${PKG_VERSION} (${ARCH})"
echo "=========================================="

# 清理
rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/sbin"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/bin"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/share/mosquitto-webui"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/mosquitto"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/var/log/mosquitto"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/var/lib/mosquitto"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/var/lib/mosquitto-webui"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system"

# 1. 复制 mosquitto 二进制
echo "[1/7] 复制 mosquitto 二进制..."
cp /usr/local/sbin/mosquitto \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/sbin/mosquitto"
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/sbin/mosquitto"

# 2. 复制 Go 后端二进制
echo "[2/7] 复制 Go 后端二进制..."
cp /tmp/mosquitto-bin/stage/mosquitto-webui \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/bin/mosquitto-webui"
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/bin/mosquitto-webui"

# 3. 复制 Web UI 静态文件
echo "[3/7] 复制 Web UI 文件..."
cp -r webui/* \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/share/mosquitto-webui/"

# 4. 配置文件
echo "[4/7] 配置文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/mosquitto/mosquitto.conf" << 'EOF'
# Mosquitto 配置文件
pid_file /var/run/mosquitto/mosquitto.pid
persistence true
persistence_location /var/lib/mosquitto/

# MQTT 默认端口
listener 1883
allow_anonymous true

# WebSocket 端口
listener 8080
protocol websockets
allow_anonymous true

# 日志
log_dest file /var/log/mosquitto/mosquitto.log
log_dest stdout
EOF

# 5. systemd 服务文件
echo "[5/7] systemd 服务文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system/mosquitto.service" << EOF
[Unit]
Description=Mosquitto MQTT Broker
After=network.target

[Service]
Type=notify
ExecStart=/usr/local/sbin/mosquitto -c /etc/mosquitto/mosquitto.conf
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
ExecStart=/usr/local/bin/mosquitto-webui
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# 6. DEBIAN 控制文件
echo "[6/7] 打包控制文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/control" << EOF
Package: ${PKG_NAME}
Version: ${PKG_VERSION}
Section: net
Priority: optional
Architecture: ${ARCH}
Depends: openssl, libssl3
Maintainer: agoraflux <29398217@qq.com>
Description: Mosquitto MQTT Broker + 中文 Web UI 控制端
 Mosquitto MQTT Broker 自编译全功能版，附带中文 Web UI 控制面板。
 支持: TLS/SSL, WebSocket, 持久化, ACL, 桥接, 动态安全, SQLite 数据库, 登录认证。
 零 Python 依赖，纯 Go 后端单二进制。
EOF

# 7. postinst
echo "[7/7] postinst..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/postinst" << 'EOF'
#!/bin/bash
set -e

# 创建用户
if ! id -u mosquitto &>/dev/null; then
    useradd -r -s /sbin/nologin mosquitto
fi

# 创建目录
mkdir -p /var/run/mosquitto
mkdir -p /var/log/mosquitto
mkdir -p /var/lib/mosquitto
mkdir -p /var/lib/mosquitto-webui
chown -R mosquitto:mosquitto /var/run/mosquitto /var/log/mosquitto /var/lib/mosquitto
chown -R mosquitto:mosquitto /var/lib/mosquitto-webui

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
echo ""
echo "构建 .deb 包..."
cd "${BUILD_DIR}"
dpkg-deb --build "${PKG_NAME}-${PKG_VERSION}" "../${PKG_NAME}_${PKG_VERSION}_${ARCH}.deb"

echo ""
echo "=========================================="
echo " .deb 打包完成!"
echo " 文件: ${BUILD_DIR}/../${PKG_NAME}_${PKG_VERSION}_${ARCH}.deb"
echo "=========================================="

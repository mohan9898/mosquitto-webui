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

# 用户管理依赖 mosquitto_passwd，Go 后端从可执行文件同目录解析，需与后端同放 /usr/local/bin
echo "[2b/7] 复制 mosquitto_passwd 工具..."
if [ -f /usr/local/bin/mosquitto_passwd ]; then
  cp /usr/local/bin/mosquitto_passwd \
     "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/bin/mosquitto_passwd"
elif [ -f /tmp/mosquitto-bin/stage/mosquitto_passwd ]; then
  cp /tmp/mosquitto-bin/stage/mosquitto_passwd \
     "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/bin/mosquitto_passwd"
else
  echo "警告: 未找到 mosquitto_passwd，用户管理功能将不可用" >&2
fi
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/usr/local/bin/mosquitto_passwd" 2>/dev/null || true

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
# 方案 A：broker 由 Go 后端以子进程方式统一管理（与 tar.gz 交付一致），
# 不再单独注册 mosquitto.service，避免两个服务同时监听 1883/8080 造成端口冲突。
echo "[5/7] systemd 服务文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system/mosquitto-webui.service" << EOF
[Unit]
Description=Mosquitto Web UI 控制端
After=network.target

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
Depends: openssl, libssl3, libcjson1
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

# 启用并启动服务（仅当 systemd 作为 PID 1 运行时）
# 容器/Docker 等环境 PID 1 非 systemd，systemctl 会失败并使 postinst 退出码非 0，
# 导致包处于半配置状态。此时跳过服务管理，改为提示手动启动。
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    systemctl enable mosquitto-webui.service
    systemctl start mosquitto-webui.service
    START_MODE="systemd 服务已启动（broker 由 WebUI 后端以子进程管理）"
else
    START_MODE="未检测到 systemd，服务未自动启动；请手动运行: /usr/local/bin/mosquitto-webui"
fi

echo "=========================================="
echo " Mosquitto Web UI 安装完成!"
echo " 启动状态: $START_MODE"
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
if [ -d /run/systemd/system ]; then
    systemctl stop mosquitto-webui.service 2>/dev/null || true
fi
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

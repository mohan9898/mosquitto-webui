#!/bin/bash
# ============================================================
# .deb 打包脚本
# 将 mosquitto + Web UI + Go 后端打包为 .deb 安装包
# 安装布局：/opt/mosquitto/（与 tar.gz 自包含布局一致）
# ============================================================
set -e

VERSION="2.1.4"
WEBUI_VERSION="1.2.4"
BUILD_DIR="/tmp/mosquitto-deb"
PKG_NAME="mosquitto-webui"
PKG_VERSION="${VERSION}-${WEBUI_VERSION}"
ARCH=$(dpkg --print-architecture)
OPT_DIR="/opt/mosquitto"

echo "=========================================="
echo " 打包 ${PKG_NAME} ${PKG_VERSION} (${ARCH})"
echo " 安装布局: ${OPT_DIR}"
echo "=========================================="

# 清理
rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/webui"
mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system"

# 1. 复制 mosquitto 二进制（与后端同目录，后端按 exe 同目录解析）
# 顶层脚本经 compile-mosquitto.sh 装到 /usr/local；二进制构建脚本 cmake 装到 stage/sbin。
# 两个来源都探测，避免单独运行本脚本时因缺 /usr/local 安装而中断。
echo "[1/7] 复制 mosquitto 二进制..."
MOSQ_SRC=""
for candidate in /usr/local/sbin/mosquitto /tmp/mosquitto-bin/stage/sbin/mosquitto /tmp/mosquitto-bin/stage/mosquitto; do
  if [ -f "$candidate" ]; then MOSQ_SRC="$candidate"; break; fi
done
if [ -z "$MOSQ_SRC" ]; then
  echo "错误: 未找到 mosquitto 二进制（/usr/local/sbin 或 stage）" >&2
  exit 1
fi
cp "$MOSQ_SRC" "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/mosquitto"
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/mosquitto"

# 1b. 官方插件（动态安全/ACL/密码文件/SQLite持久化/Sparkplug）+ 第三方动态库
# 插件式认证（2.1 起替代废弃的 password_file/acl_file 选项）依赖这两个目录
echo "[1b/7] 复制官方插件与动态库..."
if [ -d /tmp/mosquitto-bin/stage/lib ]; then
  mkdir -p "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/lib"
  cp /tmp/mosquitto-bin/stage/lib/mosquitto_*.so \
     "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/lib/"
else
  echo "警告: 未找到插件目录 stage/lib，插件式认证将不可用" >&2
fi
if [ -d /tmp/mosquitto-bin/stage/libs ]; then
  cp -r /tmp/mosquitto-bin/stage/libs \
     "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/libs"
fi

# 2. 复制 Go 后端二进制 + mosquitto_passwd（同目录，用户管理依赖同目录解析）
echo "[2/7] 复制 Go 后端二进制..."
WEBUI_BIN=""
for candidate in /tmp/mosquitto-bin/stage/mosquitto-webui /usr/local/bin/mosquitto-webui; do
  if [ -f "$candidate" ]; then WEBUI_BIN="$candidate"; break; fi
done
if [ -z "$WEBUI_BIN" ]; then
  echo "错误: 未找到 Go 后端二进制（stage 或 /usr/local/bin）" >&2
  exit 1
fi
cp "$WEBUI_BIN" "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/mosquitto-webui"
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/mosquitto-webui"

echo "[2b/7] 复制 mosquitto_passwd 工具..."
if [ -f /usr/local/bin/mosquitto_passwd ]; then
  cp /usr/local/bin/mosquitto_passwd \
     "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/mosquitto_passwd"
elif [ -f /tmp/mosquitto-bin/stage/bin/mosquitto_passwd ]; then
  cp /tmp/mosquitto-bin/stage/bin/mosquitto_passwd \
     "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/mosquitto_passwd"
else
  echo "警告: 未找到 mosquitto_passwd，用户管理功能将不可用" >&2
fi
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/mosquitto_passwd" 2>/dev/null || true

# 3. 复制 Web UI 静态文件
echo "[3/7] 复制 Web UI 文件..."
cp -r webui/* \
   "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/opt/mosquitto/webui/"

# 4. systemd 服务文件
# 方案 A：broker 由 Go 后端以子进程方式统一管理（与 tar.gz 交付一致），
# 不再单独注册 mosquitto.service，避免两个服务同时监听 1883/8080 造成端口冲突。
echo "[4/7] systemd 服务文件..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/etc/systemd/system/mosquitto-webui.service" << EOF
[Unit]
Description=Mosquitto Web UI 控制端
After=network.target

[Service]
Type=simple
WorkingDirectory=${OPT_DIR}
ExecStart=${OPT_DIR}/mosquitto-webui
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# 5. DEBIAN 控制文件
echo "[5/7] 打包控制文件..."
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
 安装目录: /opt/mosquitto
 支持: TLS/SSL, WebSocket, 持久化, ACL, 桥接, 动态安全, SQLite 数据库, 登录认证。
 零 Python 依赖，纯 Go 后端单二进制。
EOF

# 6. postinst
echo "[6/7] postinst..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/postinst" << EOF
#!/bin/bash
set -e

OPT_DIR=${OPT_DIR}

# 创建用户（mosquitto 进程自身会 drop 权限）
if ! id -u mosquitto &>/dev/null; then
    useradd -r -s /sbin/nologin mosquitto 2>/dev/null || true
fi

# 运行时目录（数据集中存放于 /opt/mosquitto/data）
mkdir -p "\$OPT_DIR/data" "\$OPT_DIR/run"

# 旧版本（<1.2.0，安装于 /usr/local）数据迁移
OLD_WEBUI_DB="/var/lib/mosquitto-webui/webui.db"
OLD_PASSWD="/etc/mosquitto/passwd"
if [ -f "\$OLD_WEBUI_DB" ] && [ ! -f "\$OPT_DIR/data/webui.db" ]; then
    cp -a "\$OLD_WEBUI_DB" "\$OPT_DIR/data/webui.db"
    echo "已迁移旧版 WebUI 数据: \$OLD_WEBUI_DB -> \$OPT_DIR/data/webui.db"
fi
if [ -f "\$OLD_PASSWD" ] && [ ! -s "\$OPT_DIR/data/passwd" ]; then
    cp -a "\$OLD_PASSWD" "\$OPT_DIR/data/passwd"
    chmod 0644 "\$OPT_DIR/data/passwd"
    echo "已迁移旧版 MQTT 设备账号: \$OLD_PASSWD -> \$OPT_DIR/data/passwd"
fi

# 命令行软链（使 mosquitto-webui 命令全局可用；后端会解析软链定位真实目录）
ln -sf "\$OPT_DIR/mosquitto-webui" /usr/local/bin/mosquitto-webui

# 启用并启动服务（仅当 systemd 作为 PID 1 运行时）
# 容器/Docker 等环境 PID 1 非 systemd，systemctl 会失败并使 postinst 退出码非 0，
# 导致包处于半配置状态。此时跳过服务管理，改为提示手动启动。
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    systemctl enable mosquitto-webui.service
    systemctl start mosquitto-webui.service
    START_MODE="systemd 服务已启动（broker 由 WebUI 后端以子进程管理）"
else
    START_MODE="未检测到 systemd，服务未自动启动；请手动运行: \$OPT_DIR/mosquitto-webui"
fi

echo "=========================================="
echo " Mosquitto Web UI 安装完成!"
echo " 安装目录: \$OPT_DIR"
echo " 数据目录: \$OPT_DIR/data"
echo " 启动状态: \$START_MODE"
echo " MQTT 端口: 1883"
echo " WebSocket: 8080"
echo " Web UI:    http://localhost:8081"
echo " 默认账号: admin / admin123"
echo "=========================================="
EOF
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/postinst"

# 7. prerm + postrm
echo "[7/7] prerm / postrm..."
cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/prerm" << 'EOF'
#!/bin/bash
set -e
if [ -d /run/systemd/system ]; then
    systemctl stop mosquitto-webui.service 2>/dev/null || true
fi
EOF
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/prerm"

cat > "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/postrm" << 'EOF'
#!/bin/bash
# 清理 postinst 创建的非 dpkg 托管文件；数据目录保留供重装恢复
rm -f /usr/local/bin/mosquitto-webui
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload 2>/dev/null || true
fi
echo "Mosquitto Web UI 已卸载；历史数据保留在 /opt/mosquitto/data，确认不需要可手动删除。"
EOF
chmod 755 "${BUILD_DIR}/${PKG_NAME}-${PKG_VERSION}/DEBIAN/postrm"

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

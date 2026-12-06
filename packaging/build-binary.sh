#!/bin/bash
# ============================================================
# 单文件二进制打包脚本
# 将 mosquitto + Web UI + 后端打包为单个可执行文件
# 输出: mosquitto-webui.bin (自解压+运行)
# ============================================================
set -e

VERSION="2.1.4"
WEBUI_VERSION="1.2.7"
BUILD_DIR="/tmp/mosquitto-bin"
PKG_NAME="mosquitto-webui"
OUTPUT="${PKG_NAME}_${VERSION}-${WEBUI_VERSION}_linux_amd64.bin"
ARCH=$(dpkg --print-architecture)

echo "=========================================="
echo " 单文件二进制打包 ${PKG_NAME} ${VERSION}"
echo "=========================================="

# 清理
rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}/stage"

# ============ 1. 编译 mosquitto (静态) ============
echo "[1/5] 编译 mosquitto (静态链接)..."
apt-get update -qq
apt-get install -y -qq build-essential libssl-dev libc-ares-dev uuid-dev \
    libwebsockets-dev libuv1-dev pkg-config

cd "${BUILD_DIR}"
curl -fsSL "https://mosquitto.org/files/source/mosquitto-${VERSION}.tar.gz" -o mosquitto.tar.gz
tar xzf mosquitto.tar.gz
cd "mosquitto-${VERSION}"

./configure \
  --prefix="${BUILD_DIR}/stage" \
  --with-sys-tls \
  --with-sys-tls-malloc \
  --with-sasl \
  --with-ldns \
  --with-websockets \
  --with-libc-ares \
  --with-libuuid \
  --enable-shared=no \
  --enable-static=yes \
  --with-docs=no

make -j"$(nproc)"
make install

echo "  mosquitto 编译完成: ${BUILD_DIR}/stage/usr/local/sbin/mosquitto"

# ============ 2. 准备 Web UI ============
echo "[2/5] 准备 Web UI..."
STAGE="${BUILD_DIR}/stage"
mkdir -p "${STAGE}/webui"
cp -r webui/* "${STAGE}/webui/"
mkdir -p "${STAGE}/backend"
cp backend/server.py "${STAGE}/backend/server.py"
cp backend/requirements.txt "${STAGE}/backend/requirements.txt"

# ============ 3. 安装 Python 依赖 + PyInstaller ============
echo "[3/5] 安装 Python 依赖 + PyInstaller..."
pip3 install --quiet flask flask-cors paho-mqtt websocket-client bcrypt PyJWT pyinstaller

# ============ 4. PyInstaller 打包后端 ============
echo "[4/5] PyInstaller 打包后端..."
cd "${BUILD_DIR}/stage/backend"

# 创建 PyInstaller spec
cat > server.spec << 'SPEC'
# -*- mode: python ; coding: utf-8 -*-
block_cipher = None

a = Analysis(
    ['server.py'],
    pathex=[],
    binaries=[],
    datas=[
        ('../webui', 'webui'),
    ],
    hiddenimports=[],
    hookspath=[],
    hooksconfig={},
    runtime_hooks=[],
    excludes=[],
    win_no_prefer_redirects=False,
    win_private_assemblies=False,
    cipher=block_cipher,
    noarchive=False,
)
pyz = PYZ(a.pure, a.zipped_data, cipher=block_cipher)

exe = EXE(
    pyz,
    a.scripts,
    a.binaries,
    a.zipfiles,
    a.datas,
    [],
    name='mosquitto-webui-backend',
    debug=False,
    bootloader_ignore_signals=False,
    strip=False,
    upx=True,
    upx_exclude=[],
    runtime_tmpdir=None,
    console=True,
    disable_windowed_traceback=False,
    target_arch=None,
    codesign_identity=None,
    entitlements_file=None,
)
SPEC

pyinstaller --onefile --name mosquitto-webui-backend server.spec \
    --distpath "${BUILD_DIR}/stage" \
    --workpath "${BUILD_DIR}/build" \
    --specpath "${BUILD_DIR}/stage/backend" \
    --noconfirm 2>/dev/null

echo "  后端打包完成: ${BUILD_DIR}/stage/mosquitto-webui-backend"

# ============ 5. 创建启动脚本 + 自解压 ============
echo "[5/5] 创建自解压二进制..."
STAGE="${BUILD_DIR}/stage"

# 启动脚本
cat > "${STAGE}/launcher.sh" << 'LAUNCHER'
#!/bin/bash
# Mosquitto Web UI 启动器
set -e

# 临时目录
TMPDIR=$(mktemp -d)
trap "rm -rf ${TMPDIR}" EXIT

# 解压 payload
cd "${TMPDIR}"
tail -n +${SKIP_LINES} "${0}" | tar xzf -

# 路径
MOSQUITTO_BIN="${TMPDIR}/mosquitto"
WEBUI_DIR="${TMPDIR}/webui"
BACKEND="${TMPDIR}/mosquitto-webui-backend"
CONF="${TMPDIR}/mosquitto.conf"

# 创建运行目录
RUNDIR="${HOME}/.mosquitto-webui"
mkdir -p "${RUNDIR}/mosquitto"
mkdir -p "${RUNDIR}/webui"
mkdir -p "${RUNDIR}/logs"
mkdir -p "${RUNDIR}/data"

# 配置文件
cat > "${CONF}" << 'CONF'
pid_file /tmp/mosquitto-webui.pid
persistence true
persistence_location /tmp/mosquitto-webui/
listener 1883
allow_anonymous true
listener 8080
protocol websockets
allow_anonymous true
log_dest file /tmp/mosquitto-webui/mosquitto.log
log_dest stdout
CONF

# 复制 Web UI
cp -r "${WEBUI_DIR}"/* "${RUNDIR}/webui/"

echo "=========================================="
echo " Mosquitto Web UI 启动中..."
echo "=========================================="

# 启动 mosquitto
echo "[mosquitto] 启动 MQTT Broker (端口 1883)..."
"${MOSQUITTO_BIN}" -c "${CONF}" &
MOSQUITTO_PID=$!

sleep 2

# 启动 Web UI 后端
echo "[webui] 启动 Web UI 控制端 (端口 8081)..."
cd "${RUNDIR}/webui"
"${BACKEND}" &
BACKEND_PID=$!

echo ""
echo "=========================================="
echo " ✅ 所有服务已启动!"
echo " MQTT:     1883"
echo " WebSocket: 8080"
echo " Web UI:   http://localhost:8081"
echo " 默认账号: admin / admin123"
echo "=========================================="
echo " 按 Ctrl+C 停止所有服务"

# 等待
wait -n $MOSQUITTO_PID $BACKEND_PID
LAUNCHER

# 打包 payload (所有运行时文件)
cd "${STAGE}"
tar czf "${BUILD_DIR}/payload.tar.gz" \
    mosquitto \
    webui/ \
    mosquitto-webui-backend \
    launcher.sh

# 计算 payload 行数
SKIP_LINES=$(wc -l < "${BUILD_DIR}/header.sh" 2>/dev/null || echo 0)

# 创建自解压文件
echo "创建自解压文件..."
cat > "${BUILD_DIR}/header.sh" << HEADER
#!/bin/bash
# Mosquitto Web UI 单文件二进制
# 自解压 + 自动运行
SKIP_LINES=1
HEADER

# 合并 header + payload
cat "${BUILD_DIR}/header.sh" > "${BUILD_DIR}/${OUTPUT}"
echo "" >> "${BUILD_DIR}/${OUTPUT}"
cat "${BUILD_DIR}/payload.tar.gz" >> "${BUILD_DIR}/${OUTPUT}"

chmod +x "${BUILD_DIR}/${OUTPUT}"

echo ""
echo "=========================================="
echo " 单文件二进制打包完成!"
echo " 文件: ${BUILD_DIR}/${OUTPUT}"
echo " 用法: chmod +x ${OUTPUT} && ./${OUTPUT}"
echo "=========================================="

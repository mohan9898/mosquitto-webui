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

# Generate launcher
cat > launcher.sh << 'LAUNCHER'
#!/bin/bash
set -e
TMPDIR=$(mktemp -d)
trap "rm -rf ${TMPDIR}" EXIT
cd ${TMPDIR}
tail -n +3 ${0} | tar xzf -
RUNDIR=/opt/mosquitto
mkdir -p ${RUNDIR}/etc ${RUNDIR}/var/lib/mosquitto ${RUNDIR}/var/lib/mosquitto-webui ${RUNDIR}/var/log/mosquitto ${RUNDIR}/var/run/mosquitto ${RUNDIR}/etc/certs
openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
    -keyout ${RUNDIR}/etc/certs/server.key \
    -out ${RUNDIR}/etc/certs/server.crt \
    -subj "/CN=mosquitto-webui" 2>/dev/null
chmod 600 ${RUNDIR}/etc/certs/server.key
cat > ${TMPDIR}/mosquitto.conf << 'CONF'
pid_file /opt/mosquitto/var/run/mosquitto/mosquitto.pid
persistence true
persistence_location /opt/mosquitto/var/lib/mosquitto/
listener 1883
allow_anonymous true
listener 8883
protocol mqtt
certfile /opt/mosquitto/etc/certs/server.crt
keyfile /opt/mosquitto/etc/certs/server.key
tls_version tlsv1.2
allow_anonymous true
listener 8080
protocol websockets
allow_anonymous true
log_dest file /opt/mosquitto/var/log/mosquitto/mosquitto.log
log_dest stdout
CONF
cp -r ${TMPDIR}/webui/* ${RUNDIR}/share/mosquitto-webui/ 2>/dev/null || mkdir -p ${RUNDIR}/share/mosquitto-webui && cp -r ${TMPDIR}/webui/* ${RUNDIR}/share/mosquitto-webui/
${TMPDIR}/mosquitto -c ${TMPDIR}/mosquitto.conf &
MPID=$!
sleep 2
${TMPDIR}/mosquitto-webui &
BPID=$!
echo ==========================================
echo Mosquitto Web UI Started!
echo MQTT: 1883 | WebSocket: 8080
echo Web UI: http://localhost:8081
echo Account: admin / admin123
echo ==========================================
wait -n $MPID $BPID
LAUNCHER

chmod +x launcher.sh
cp "${STAGE}/sbin/mosquitto" "${STAGE}/mosquitto"
tar czf /tmp/payload.tar.gz mosquitto webui/ mosquitto-webui launcher.sh
echo '#!/bin/bash' > mosquitto-webui_arm64.bin
echo 'SKIP_LINES=1' >> mosquitto-webui_arm64.bin
cat /tmp/payload.tar.gz >> mosquitto-webui_arm64.bin
chmod +x mosquitto-webui_arm64.bin
cp mosquitto-webui_arm64.bin "${WORKSPACE}/"

# Verify
echo "=== Verification ==="
ls -la "${WORKSPACE}/mosquitto-webui_arm64.bin"
file "${WORKSPACE}/mosquitto-webui_arm64.bin"
echo "=== Build complete ==="

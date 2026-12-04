name: Build Mosquitto WebUI

on:
  push:
    branches: [main]
    tags: ['v*']
  workflow_dispatch:

jobs:
  build-deb:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Compile Mosquitto
        run: |
          chmod +x build/compile-mosquitto.sh
          sudo ./build/compile-mosquitto.sh

      - name: Build .deb
        run: |
          chmod +x packaging/build-deb.sh
          packaging/build-deb.sh
          cp /tmp/mosquitto-webui_*.deb ./

      - name: Upload .deb artifact
        uses: actions/upload-artifact@v4
        with:
          name: mosquitto-webui-deb
          path: mosquitto-webui_*.deb

  build-binary:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Compile Mosquitto (static)
        run: |
          sudo apt-get update
          sudo apt-get install -y build-essential cmake libssl-dev libc-ares-dev uuid-dev pkg-config libsystemd-dev libcjson-dev xsltproc docbook-xsl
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

      - name: Install deps + PyInstaller
        run: pip3 install --quiet flask flask-cors paho-mqtt websocket-client bcrypt PyJWT pyinstaller

      - name: Create PyInstaller spec
        run: |
          STAGE=/tmp/mosquitto-bin/stage
          mkdir -p "${STAGE}/webui"
          cp -r webui/* "${STAGE}/webui/"
          mkdir -p "${STAGE}/backend"
          cp backend/server.py "${STAGE}/backend/server.py"
          cp backend/requirements.txt "${STAGE}/backend/requirements.txt"
          cd "${STAGE}/backend"
          python3 -c "
          spec = '''block_cipher = None
          a = Analysis(['server.py'], pathex=[], binaries=[], datas=[('../webui', 'webui')],
              hiddenimports=[], hookspath=[], hooksconfig={}, runtime_hooks=[],
              excludes=[], cipher=block_cipher, noarchive=False)
          pyz = PYZ(a.pure, a.zipped_data, cipher=block_cipher)
          exe = EXE(pyz, a.scripts, a.binaries, a.zipfiles, a.datas, [],
              name='mosquitto-webui-backend', debug=False, strip=False, upx=True,
              upx_exclude=[], runtime_tmpdir=None, console=True)
          '''
          with open('server.spec', 'w') as f:
              f.write(spec)
          "

      - name: Build single binary
        run: |
          STAGE=/tmp/mosquitto-bin/stage
          cd "${STAGE}/backend"
          pyinstaller server.spec --distpath "${STAGE}" --workpath /tmp/build --noconfirm

          cd "${STAGE}"
          python3 -c "
          launcher = '''#!/bin/bash
          set -e
          TMPDIR=\$(mktemp -d)
          trap \"rm -rf \${TMPDIR}\" EXIT
          cd \${TMPDIR}
          tail -n +1 \${0} | tar xzf -
          RUNDIR=/opt/mosquitto
          mkdir -p \${RUNDIR}/etc \${RUNDIR}/var/lib/mosquitto \${RUNDIR}/var/lib/mosquitto-webui \${RUNDIR}/var/log/mosquitto \${RUNDIR}/var/run/mosquitto \${RUNDIR}/etc/certs
          openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
              -keyout \${RUNDIR}/etc/certs/server.key \
              -out \${RUNDIR}/etc/certs/server.crt \
              -subj "/CN=mosquitto-webui" 2>/dev/null
          chmod 600 \${RUNDIR}/etc/certs/server.key
          cat > \${TMPDIR}/mosquitto.conf << 'CONF'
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
          cp -r \${TMPDIR}/webui/* \${RUNDIR}/share/mosquitto-webui/ 2>/dev/null || mkdir -p \${RUNDIR}/share/mosquitto-webui && cp -r \${TMPDIR}/webui/* \${RUNDIR}/share/mosquitto-webui/
          \${TMPDIR}/mosquitto -c \${TMPDIR}/mosquitto.conf &
          MPID=\$!
          sleep 2
          cd \${RUNDIR}/share/mosquitto-webui
          \${TMPDIR}/mosquitto-webui-backend &
          BPID=\$!
          echo ==========================================
          echo Mosquitto Web UI Started!
          echo MQTT: 1883 | WebSocket: 8080
          echo Web UI: http://localhost:8081
          echo Account: admin / admin123
          echo ==========================================
          wait -n \$MPID \$BPID
          '''
          with open('launcher.sh', 'w') as f:
              f.write(launcher)
          "
          chmod +x launcher.sh
          cp "${STAGE}/sbin/mosquitto" "${STAGE}/mosquitto"
          tar czf /tmp/payload.tar.gz mosquitto webui/ mosquitto-webui-backend launcher.sh
          echo '#!/bin/bash' > mosquitto-webui.bin
          echo 'SKIP_LINES=1' >> mosquitto-webui.bin
          cat /tmp/payload.tar.gz >> mosquitto-webui.bin
          chmod +x mosquitto-webui.bin

      - name: Copy binary to workspace
        run: cp /tmp/mosquitto-bin/stage/mosquitto-webui.bin ./mosquitto-webui.bin

      - name: Upload binary artifact
        uses: actions/upload-artifact@v4
        with:
          name: mosquitto-webui-binary
          path: mosquitto-webui.bin

  release:
    needs: [build-deb, build-binary]
    runs-on: ubuntu-latest
    if: startsWith(github.ref, 'refs/tags/')
    permissions:
      contents: write
    steps:
      - uses: actions/checkout@v4

      - name: Download all artifacts
        uses: actions/download-artifact@v4
        with:
          path: artifacts

      - name: Create Release
        uses: softprops/action-gh-release@v1
        with:
          files: |
            artifacts/mosquitto-webui-deb/*.deb
            artifacts/mosquitto-webui-binary/*.bin

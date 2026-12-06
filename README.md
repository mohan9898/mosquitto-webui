# mosquitto-webui

Mosquitto MQTT Broker 自编译 + 中文 Web UI 控制端，支持所有控制功能，.deb / 二进制部署

> 🐣 **新手用户请先看**：[小白使用教程](./小白使用教程.md) —— 从下载安装到连上第一个设备，全程保姆级图文步骤。

---

## 📦 支持平台

| 架构 | 平台 | .deb | 二进制 |
|------|------|------|--------|
| x86_64 (amd64) | Ubuntu 22.04/24.04, Debian 12/13, CentOS 9 | ✅ | ✅ |
| ARM64 (aarch64) | Ubuntu 22.04/24.04, Debian 12/13, CentOS 9 | ✅ | ✅ |

> 适用于 Intel/AMD 服务器和 ARM 服务器（如 AWS Graviton、Oracle Ampere、Apple Silicon 虚拟机等）。
> .deb 基于 Ubuntu 24.04 (glibc 2.39) 编译，兼容所有 glibc ≥ 2.39 的系统（包括 Debian 13/trixie）。

---

## 📦 安装方式

### 方式一：.deb 安装包（推荐 Debian/Ubuntu 用户）

**x86_64 (amd64)：**
```bash
wget https://github.com/mohan9898/mosquitto-webui/releases/latest/download/mosquitto-webui_2.1.4-1.1.0_amd64.deb
sudo dpkg -i mosquitto-webui_2.1.4-1.1.0_amd64.deb
```

**ARM64 (aarch64)：**
```bash
wget https://github.com/mohan9898/mosquitto-webui/releases/latest/download/mosquitto-webui_2.1.4-1.1.0_arm64.deb
sudo dpkg -i mosquitto-webui_2.1.4-1.1.0_arm64.deb
```

**通用安装（自动匹配架构）：**
```bash
ARCH=$(dpkg --print-architecture)
wget https://github.com/mohan9898/mosquitto-webui/releases/latest/download/mosquitto-webui_2.1.4-1.1.0_${ARCH}.deb
sudo dpkg -i mosquitto-webui_2.1.4-1.1.0_${ARCH}.deb
```

**启动服务：**
```bash
sudo systemctl start mosquitto-webui
sudo systemctl enable mosquitto-webui   # 开机自启
sudo systemctl status mosquitto-webui
```

### 方式二：单文件二进制（通用 Linux）

> 📦 **`.bin` 文件是什么？**
>
> `.bin` 是一个**自解压安装包**（self-extracting installer），不是传统意义的编译二进制。它由一个 bash 脚本头 + tar.gz 压缩包组成：
>
> ```
> mosquitto-webui_amd64.bin
> ├── 第 1 行: #!/bin/bash          ← bash 解释器
> ├── 第 2 行: SKIP_LINES=1          ← 告诉脚本跳过自身 2 行
> └── 第 3 行起: tar.gz 压缩包        ← 包含 mosquitto + Web UI + 后端
> ```
>
> **运行原理**：执行时 bash 读取自身文件，跳过前 2 行，将剩余内容解压到临时目录，然后自动启动 mosquitto 和 Web UI 后端。
>
> **包含内容**：
> - `mosquitto` — MQTT Broker 主程序（编译好的 ELF 二进制）
> - `mosquitto-webui` — Go 编译的后端（单静态二进制，零依赖）
> - `webui/` — Web UI 前端静态文件
> - `launcher.sh` — 启动脚本（生成 TLS 证书、创建目录、启动服务）
>
> **运行方法**：

**x86_64 (amd64)：**
```bash
wget https://github.com/mohan9898/mosquitto-webui/releases/latest/download/mosquitto-webui_amd64.bin
chmod +x mosquitto-webui_amd64.bin
sudo ./mosquitto-webui_amd64.bin
```

**ARM64 (aarch64)：**
```bash
wget https://github.com/mohan9898/mosquitto-webui/releases/latest/download/mosquitto-webui_arm64.bin
chmod +x mosquitto-webui_arm64.bin
sudo ./mosquitto-webui_arm64.bin
```

> ⚠️ `.bin` 方式不会注册 systemd 服务，`Ctrl+C` 停止后需重新执行命令启动。如需开机自启请使用 `.deb` 方式。

### 方式三：Docker

```bash
# 构建镜像
docker build -t mosquitto-webui .

# 运行容器
docker run -d --name mosquitto-webui \
  -p 1883:1883 \
  -p 8883:8883 \
  -p 8080:8080 \
  -p 8081:8081 \
  mosquitto-webui
```

---

## 🔐 首次登录

| 项目 | 值 |
|------|-----|
| 地址 | `http://你的服务器IP:8081` |
| 用户名 | `admin` |
| 密码 | `admin123` |

> ⚠️ **首次登录后请立即修改密码！**

---

## 💻 系统版本支持

Web UI 自动检测并显示当前系统信息，包括：

| 信息项 | 说明 | 检测方式 |
|--------|------|----------|
| 操作系统 | 系统名称（如 Ubuntu、Debian） | `/etc/os-release` NAME 字段 |
| 系统版本 | 系统版本号（如 22.04、12） | `/etc/os-release` VERSION 字段 |
| 内核版本 | Linux 内核版本 | `uname -r` |
| 系统架构 | CPU 架构（x86_64、aarch64） | `uname -m` |
| Go 版本 | 后端 Go 版本 | `mosquitto-webui -version` 或运行时检测 |
| Mosquitto 版本 | Broker 版本号 | `mosquitto -h` 输出 |
| 主机名 | 服务器主机名 | `socket.gethostname()` |
| 运行时间 | 系统运行时间 | `uptime -p` |

> 📍 在 Web UI「系统控制」页面可查看以上所有信息。

---

## 🌐 端口说明

| 端口 | 协议 | 用途 |
|------|------|------|
| 1883 | MQTT | 标准 MQTT 通信（明文） |
| 8883 | MQTT/TLS | 加密 MQTT 通信（自签名证书） |
| 8080 | WebSocket | MQTT over WebSocket（前端连接用） |
| 8081 | HTTP | Web UI 控制面板 |

---

## 📖 功能使用指南

### 一、基础监控

#### 📊 仪表盘（Dashboard）
- 查看 Broker 运行状态、连接数、消息速率
- 系统资源使用情况（CPU、内存）
- 快速操作按钮（重启、重新加载配置）

#### 📡 主题监控（Topics）
- 查看后端订阅到的最近消息（最多 200 条）
- 按主题筛选查看消息内容

#### 📈 统计信息（Stats）
- 消息收发统计
- 连接/断开事件记录
- 主题数量趋势

---

### 二、消息操作

#### 📤 消息发布（Publish）
- 选择主题（topic）发布消息
- 支持 QoS 0/1/2 三种质量等级
- 支持 Retained 消息（保留消息）
- 支持遗嘱消息（Will Message）

#### 📌 保留消息（Retain）
- 列出当前 Broker 上所有 retained 主题（查询时由 Broker 重放采集）
- 删除指定主题的保留消息（按 MQTT 规范发布 retained 空消息清除）

---

### 三、连接管理

#### 🔗 连接监控（Connections）
- 查看在线/累计/异常断开/桥接连接数统计
- 查看已连接客户端列表（客户端 ID、地址、连接时间）

#### 🔌 监听端口（Listeners）
- 查看当前 `mosquitto.conf` 中的监听端口与协议
- 配置行原文展示；增删端口请在「配置管理」中编辑 conf 后重载

---

### 四、配置管理

#### ⚙️ 配置管理（Config）
- 在线编辑 mosquitto.conf 配置文件（纯文本）
- 保存，或一键「保存并重载」使配置生效

#### ⏮️ 配置历史（Config History）
- 每次保存/导入配置前自动留存快照（保留最近 20 份）
- 查看快照版本与时间
- **回滚**到指定版本并重载

#### 📥 配置导入导出（Config Import/Export）
- **导出**：将当前配置下载为文件
- **导入**：上传配置文件覆盖当前配置
- 支持备份迁移

---

### 五、安全管理

#### 👤 用户管理（Users）
- 添加/删除 MQTT 认证用户
- 修改用户密码
- 查看用户列表

#### 🔒 动态安全（Dynamic Security）
- 管理动态安全角色（Role）
- 为角色分配权限（Permission）
- 基于角色的访问控制

#### 🛡️ ACL 编辑（ACL Editor）
- 在线编辑 `data/acl.conf` 文件内容
- 保存后自动加载官方 `mosquitto_acl_file` 插件（mosquitto 2.1 起 `acl_file` 选项已废弃）并重启 Broker 生效
- 内容清空时自动卸载 ACL 插件，恢复默认匿名行为

#### 📜 TLS 证书（Certs）
- 列出证书目录下的文件（文件名、大小、修改时间）
- **重新生成**自签名证书并重启 Broker 使其生效

---

### 六、高级功能

#### 🌉 桥接管理（Bridges）
- 配置 MQTT 桥接（连接其他 Broker）
- 添加/删除桥接，配置写入 `data/bridges/` 并由 `include_dir` 自动加载

#### 🌲 主题树（Topic Tree）
- 聚合后端订阅到的真实活跃主题及最近一条消息
- 按主题名排序，快速定位

#### 🧩 插件管理（Plugins）
- 列出打包携带的官方插件（动态安全、ACL、密码文件、SQLite 持久化、Sparkplug）
- 插件随安装包分发于 `lib/` 目录，无需额外安装

#### 🖥️ 系统控制（System）
- 重启 Broker
- 重新加载配置（不中断连接）
- 查看系统信息

---

### 七、日志与告警

#### 📋 日志查看（Logs）
- 实时查看 mosquitto 日志
- 按级别过滤（INFO/WARN/ERROR）
- 自动刷新

#### 📝 操作日志（Operation Logs）
- 记录所有 Web UI 操作
- 谁在什么时间做了什么操作
- 支持按时间/操作类型筛选

#### 🔔 告警通知（Alerts）
- 配置告警规则（连接数超限、CPU 过高、消息堆积等）
- 设置告警阈值
- 告警通知方式配置

---

### 八、备份恢复

#### 💾 备份恢复（Backup）
- **备份配置**：导出 mosquitto.conf
- **备份数据**：导出持久化消息
- **完整备份**：配置 + 数据一键备份
- **恢复**：从备份文件恢复

---

### 九、多 Broker 管理

#### 🌐 多 Broker（Brokers）
- 管理多个 MQTT Broker 实例
- 统一监控面板
- 跨 Broker 配置同步

---

## 🛠️ 常用命令

```bash
# 查看服务状态
sudo systemctl status mosquitto-webui

# 重启服务
sudo systemctl restart mosquitto-webui

# 查看日志
sudo journalctl -u mosquitto-webui -f

# 停止服务
sudo systemctl stop mosquitto-webui

# 卸载
sudo dpkg -r mosquitto-webui
```

---

## 📁 安装目录结构

所有文件统一安装在 `/opt/mosquitto/` 下（与 tar.gz 自包含布局一致）：

```
/opt/mosquitto/
├── mosquitto-webui         # Web UI 后端 (Go 二进制)
├── mosquitto               # Broker 主程序 (C 二进制)
├── mosquitto_passwd        # 设备账号密码工具
├── webui/                  # Web UI 前端文件
│   ├── index.html
│   ├── css/
│   └── js/
├── data/                   # 全部持久化数据（备份整个目录即完整备份）
│   ├── webui.db            # Web UI 登录数据库
│   ├── passwd              # MQTT 设备账号
│   ├── bridges/            # 桥接配置
│   └── backups/            # 备份文件
└── run/                    # 运行时（由后端自动生成）
    ├── mosquitto.conf      # 实际生效的 broker 配置
    ├── certs/              # TLS 证书
    └── log/                # broker 日志
```

> `/usr/local/bin/mosquitto-webui` 为指向后端的软链（postinst 创建），便于全局命令行启动；后端会自动解析软链定位真实目录。
> 从旧版（安装于 `/usr/local`）升级：postinst 自动迁移 `webui.db` 与设备账号到 `/opt/mosquitto/data/`。

---

## 🔧 手动编译（开发者）

```bash
# 安装编译依赖
sudo apt-get update
sudo apt-get install -y build-essential cmake golang-go \
  libssl-dev libc-ares-dev uuid-dev pkg-config \
  libsystemd-dev libcjson-dev xsltproc docbook-xsl

# 编译 Mosquitto
chmod +x build/compile-mosquitto.sh
sudo ./build/compile-mosquitto.sh

# 编译 Go 后端
cd backend-go
go mod download
CGO_ENABLED=0 go build -ldflags="-s -w" -o mosquitto-webui .

# 打包 .deb
chmod +x packaging/build-deb.sh
./packaging/build-deb.sh
```

---

## ❓ 常见问题

### Q: 启动后无法访问 Web UI？
检查 8081 端口是否被占用：
```bash
sudo ss -tlnp | grep 8081
```
如有冲突，修改 `backend-go/main.go` 中的 `Port = 8081`。

### Q: MQTT 连接不上？
检查 1883 端口：
```bash
sudo ss -tlnp | grep 1883
```
确认 mosquitto 进程正在运行。

### Q: TLS 连接失败？
8883 端口使用自签名证书，客户端需要：
- 信任自签名证书，或
- 在客户端跳过证书验证

### Q: 如何修改 Web UI 端口？
编辑 `backend-go/main.go`，修改 `Port = 8081` 为所需端口。

### Q: 忘记密码？
```bash
sudo systemctl stop mosquitto-webui
sudo rm /opt/mosquitto/data/webui.db
sudo systemctl start mosquitto-webui
```
重启后恢复默认账号 `admin / admin123`（MQTT 设备账号 `data/passwd` 不受影响）。

### Q: 支持 Debian 13 (trixie) 吗？
✅ **支持。** .deb 和 .bin 均兼容 Debian 13。原因：
- .deb 基于 Ubuntu 24.04 (glibc 2.39) 编译，Debian 13 使用 glibc 2.41+，向后兼容
- .bin 中的 mosquitto 二进制动态链接 glibc，只要目标系统 glibc ≥ 构建环境即可
- Go 后端编译为静态二进制（CGO_ENABLED=0），零系统依赖
- **不再需要 Python**，后端是纯 Go 单二进制

```bash
# Debian 13 安装 .deb
sudo apt update
sudo apt install -y openssl libssl3
wget https://github.com/mohan9898/mosquitto-webui/releases/latest/download/mosquitto-webui_2.1.4-1.1.0_amd64.deb
sudo dpkg -i mosquitto-webui_2.1.4-1.1.0_amd64.deb
```

### Q: .bin 和 .deb 有什么区别？

| 对比项 | .deb | .bin |
|--------|------|------|
| 安装方式 | `dpkg -i` | 直接执行 |
| systemd 服务 | ✅ 自动注册 | ❌ 不注册 |
| 开机自启 | ✅ 支持 | ❌ 不支持 |
| 卸载 | `dpkg -r` | 删除文件即可 |
| 适用场景 | 长期运行的服务器 | 快速测试/临时使用 |
| 依赖 | 仅需 openssl + libssl3 | 仅需 openssl |

---

## 🏗️ 技术架构

```
┌─────────────────────────────────────────┐
│           Web UI (浏览器)               │
│    http://IP:8081                       │
├─────────────────────────────────────────┤
│   前端: HTML + CSS + JavaScript         │
├─────────────────────────────────────────┤
│   后端: Go 单二进制 (mosquitto-webui)   │
│   SQLite + JWT 认证 (零 Python 依赖)   │
├────────────────┬────────────────────────┤
│  Mosquitto     │  REST API              │
│  Broker (C)    │  控制命令              │
│  :1883 MQTT    │  配置读写              │
│  :8883 MQTT/TLS│  用户/ACL管理          │
│  :8080 WS      │  日志/统计             │
└────────────────┴────────────────────────┘
```

> 🔄 v2.1.0 起后端从 Python 重写为 Go，**零 Python 依赖**，部署只需 mosquitto + Go 二进制两个文件。

---

## 📄 License

MIT

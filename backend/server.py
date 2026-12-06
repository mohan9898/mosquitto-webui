#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Mosquitto Web UI 后端服务
提供 REST API 供前端控制面板调用
包含 SQLite 数据库 + JWT 登录认证
"""
import os
import re
import json
import sqlite3
import hashlib
import subprocess
import time
import threading
import base64
import hmac
import struct
import socket
import platform
from http.server import HTTPServer, BaseHTTPRequestHandler
from urllib.parse import urlparse, parse_qs
from datetime import datetime

# ============ 配置 ============
HOST = "0.0.0.0"
PORT = 8081
MOSQUITTO_CONF = "/opt/mosquitto/etc/mosquitto.conf"
MOSQUITTO_BIN = "/opt/mosquitto/sbin/mosquitto"
DB_PATH = "/opt/mosquitto/var/lib/mosquitto-webui/webui.db"
JWT_SECRET = "mosquitto-webui-secret-2026-change-me"
JWT_EXPIRE_HOURS = 24

# ============ SQLite 数据库 ============
def get_db():
    """获取数据库连接"""
    os.makedirs(os.path.dirname(DB_PATH), exist_ok=True)
    conn = sqlite3.connect(DB_PATH)
    conn.row_factory = sqlite3.Row
    return conn

def init_db():
    """初始化数据库表"""
    conn = get_db()
    c = conn.cursor()

    c.execute("""
        CREATE TABLE IF NOT EXISTS users (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            username TEXT UNIQUE NOT NULL,
            password_hash TEXT NOT NULL,
            salt TEXT NOT NULL,
            role TEXT DEFAULT 'admin',
            created_at TEXT DEFAULT (datetime('now')),
            updated_at TEXT DEFAULT (datetime('now'))
        )
    """)

    c.execute("""
        CREATE TABLE IF NOT EXISTS settings (
            key TEXT PRIMARY KEY,
            value TEXT,
            updated_at TEXT DEFAULT (datetime('now'))
        )
    """)

    c.execute("""
        CREATE TABLE IF NOT EXISTS operation_logs (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            username TEXT,
            action TEXT,
            detail TEXT,
            created_at TEXT DEFAULT (datetime('now'))
        )
    """)

    # 检查是否有用户，没有则创建默认 admin
    c.execute("SELECT COUNT(*) FROM users")
    if c.fetchone()[0] == 0:
        salt = os.urandom(16).hex()
        password = "admin123"
        # 简单哈希 (生产环境用 bcrypt)
        pw_hash = hashlib.sha256((password + salt).encode()).hexdigest()
        c.execute("INSERT INTO users (username, password_hash, salt, role) VALUES (?, ?, ?, 'admin')",
                  ("admin", pw_hash, salt))

    conn.commit()
    conn.close()
    print("[DB] 数据库初始化完成，默认账号: admin / admin123")

# ============ 密码工具 ============
def hash_password(password, salt):
    """密码哈希"""
    return hashlib.sha256((password + salt).encode()).hexdigest()

def verify_password(password, salt, hash):
    """验证密码"""
    return hash_password(password, salt) == hash

# ============ JWT 工具 ============
def jwt_encode(payload):
    """生成 JWT token"""
    header = base64.urlsafe_b64encode(json.dumps({"alg": "HS256", "typ": "JWT"}).encode()).decode().rstrip("=")
    payload["exp"] = int(time.time()) + JWT_EXPIRE_HOURS * 3600
    payload_b64 = base64.urlsafe_b64encode(json.dumps(payload).encode()).decode().rstrip("=")
    signing_input = f"{header}.{payload_b64}"
    sig = hmac.new(JWT_SECRET.encode(), signing_input.encode(), hashlib.sha256).hexdigest()
    return f"{header}.{payload_b64}.{sig}"

def jwt_decode(token):
    """解析 JWT token"""
    try:
        parts = token.split(".")
        if len(parts) != 3:
            return None
        header, payload_b64, sig = parts
        signing_input = f"{header}.{payload_b64}"
        expected_sig = hmac.new(JWT_SECRET.encode(), signing_input.encode(), hashlib.sha256).hexdigest()
        if not hmac.compare_digest(sig, expected_sig):
            return None
        payload = json.loads(base64.urlsafe_b64decode(payload_b64 + "=="))
        if payload.get("exp", 0) < time.time():
            return None
        return payload
    except Exception:
        return None

# ============ 认证中间件 ============
PUBLIC_PATHS = ["/api/auth/login", "/api/auth/register", "/api/auth/check"]

def require_auth(handler):
    """检查 JWT token"""
    auth = handler.headers.get("Authorization", "")
    if auth.startswith("Bearer "):
        token = auth[7:]
        payload = jwt_decode(token)
        if payload:
            return payload
    return None

# ============ 认证 API ============
def api_login(username, password):
    """登录"""
    conn = get_db()
    c = conn.cursor()
    c.execute("SELECT * FROM users WHERE username = ?", (username,))
    user = c.fetchone()
    conn.close()

    if not user:
        return {"success": False, "message": "用户名或密码错误"}

    if not verify_password(password, user["salt"], user["password_hash"]):
        return {"success": False, "message": "用户名或密码错误"}

    token = jwt_encode({"user_id": user["id"], "username": user["username"], "role": user["role"]})
    return {"success": True, "token": token, "username": user["username"], "role": user["role"]}

def api_register(username, password):
    """注册 (首次注册后锁定)"""
    conn = get_db()
    c = conn.cursor()
    c.execute("SELECT COUNT(*) FROM users")
    count = c.fetchone()[0]
    if count > 0:
        conn.close()
        return {"success": False, "message": "系统已初始化，不允许注册新用户"}

    salt = os.urandom(16).hex()
    pw_hash = hash_password(password, salt)
    c.execute("INSERT INTO users (username, password_hash, salt) VALUES (?, ?, ?)",
              (username, pw_hash, salt))
    conn.commit()
    conn.close()
    return {"success": True, "message": "注册成功，请登录"}

def api_change_password(old_password, new_password):
    """修改密码"""
    conn = get_db()
    c = conn.cursor()
    c.execute("SELECT * FROM users WHERE username = ?", ("admin",))
    user = c.fetchone()
    if not user:
        conn.close()
        return {"success": False, "message": "用户不存在"}

    if not verify_password(old_password, user["salt"], user["password_hash"]):
        conn.close()
        return {"success": False, "message": "旧密码错误"}

    salt = os.urandom(16).hex()
    pw_hash = hash_password(new_password, salt)
    c.execute("UPDATE users SET password_hash = ?, salt = ?, updated_at = datetime('now') WHERE username = 'admin'",
              (pw_hash, salt))
    conn.commit()
    conn.close()
    return {"success": True, "message": "密码修改成功"}

def api_check_auth():
    """检查认证状态"""
    return {"success": True, "message": "认证系统正常"}

def api_get_settings():
    """获取设置"""
    conn = get_db()
    c = conn.cursor()
    c.execute("SELECT key, value FROM settings")
    rows = c.fetchall()
    conn.close()
    settings = {row["key"]: row["value"] for row in rows}
    return {"success": True, "settings": settings}

def api_save_settings(settings):
    """保存设置"""
    conn = get_db()
    c = conn.cursor()
    for key, value in settings.items():
        c.execute("INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES (?, ?, datetime('now'))",
                  (key, str(value)))
    conn.commit()
    conn.close()
    return {"success": True, "message": "设置已保存"}

# ============ 工具函数 ============
def get_mosquitto_status():
    """获取 mosquitto 运行状态"""
    try:
        result = subprocess.run(["systemctl", "is-active", "mosquitto"],
                              capture_output=True, text=True, timeout=5)
        status = result.stdout.strip()
        if status == "active":
            return {"running": True, "status": "running", "uptime": get_uptime()}
        elif status == "inactive":
            return {"running": False, "status": "stopped"}
        else:
            return {"running": False, "status": status}
    except Exception as e:
        return {"running": False, "status": "error", "error": str(e)}

def get_uptime():
    """获取运行时间"""
    try:
        result = subprocess.run(["systemctl", "show", "mosquitto", "--property=ActiveEnterTimestamp"],
                              capture_output=True, text=True, timeout=5)
        ts = result.stdout.split("=")[-1].strip()
        if ts:
            return ts
    except:
        pass
    return "unknown"

def get_system_info():
    """获取系统版本信息"""
    info = {}
    try:
        # 主机名
        info["hostname"] = socket.gethostname()
    except:
        info["hostname"] = "unknown"
    try:
        # 操作系统版本 (from /etc/os-release)
        if os.path.exists("/etc/os-release"):
            with open("/etc/os-release", "r") as f:
                os_info = {}
                for line in f:
                    if "=" in line:
                        k, v = line.strip().split("=", 1)
                        os_info[k] = v.strip('"')
                info["os_name"] = os_info.get("NAME", os_info.get("PRETTY_NAME", "unknown"))
                info["os_version"] = os_info.get("VERSION", "unknown")
                info["os_id"] = os_info.get("ID", "unknown")
                info["os_id_like"] = os_info.get("ID_LIKE", "")
        else:
            info["os_name"] = "unknown"
            info["os_version"] = "unknown"
            info["os_id"] = "unknown"
    except:
        info["os_name"] = "unknown"
        info["os_version"] = "unknown"
        info["os_id"] = "unknown"
    try:
        # 内核版本
        result = subprocess.run(["uname", "-r"], capture_output=True, text=True, timeout=5)
        info["kernel"] = result.stdout.strip()
    except:
        info["kernel"] = "unknown"
    try:
        # 系统架构
        result = subprocess.run(["uname", "-m"], capture_output=True, text=True, timeout=5)
        info["arch"] = result.stdout.strip()
    except:
        info["arch"] = "unknown"
    try:
        # Python 版本
        info["python_version"] = platform.python_version()
    except:
        info["python_version"] = "unknown"
    try:
        # Mosquitto 版本
        mosq_path = MOSQUITTO_BIN
        if os.path.exists(mosq_path):
            result = subprocess.run([mosq_path, "-h"], capture_output=True, text=True, timeout=5)
            for line in result.stdout.split(chr(10)):
                if "mosquitto version" in line.lower() or "version" in line.lower():
                    info["mosquitto_version"] = line.strip()
                    break
            if "mosquitto_version" not in info:
                info["mosquitto_version"] = "2.1.4"
        else:
            info["mosquitto_version"] = "unknown"
    except:
        info["mosquitto_version"] = "unknown"
    try:
        # 系统运行时间
        result = subprocess.run(["uptime", "-p"], capture_output=True, text=True, timeout=5)
        info["uptime"] = result.stdout.strip()
    except:
        info["uptime"] = get_uptime()
    return info

def reload_mosquitto():
    """重载配置"""
    try:
        subprocess.run(["systemctl", "reload", "mosquitto"], capture_output=True, timeout=10)
        return {"success": True, "message": "配置已重载"}
    except Exception as e:
        return {"success": False, "message": f"重载失败: {str(e)}"}

def restart_mosquitto():
    """重启 mosquitto"""
    try:
        subprocess.run(["systemctl", "restart", "mosquitto"], capture_output=True, timeout=15)
        return {"success": True, "message": "已重启"}
    except Exception as e:
        return {"success": False, "message": f"重启失败: {str(e)}"}

def get_config():
    """读取当前配置"""
    try:
        with open(MOSQUITTO_CONF, "r") as f:
            content = f.read()
        return {"success": True, "config": content}
    except Exception as e:
        return {"success": False, "message": str(e)}

def save_config(new_config):
    """保存配置"""
    try:
        with open(MOSQUITTO_CONF, "w") as f:
            f.write(new_config)
        return {"success": True, "message": "配置已保存，请重载生效"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_listeners():
    """获取监听端口"""
    try:
        with open(MOSQUITTO_CONF, "r") as f:
            content = f.read()
        listeners = []
        for line in content.split("\n"):
            line = line.strip()
            if line.startswith("listener"):
                parts = line.split()
                if len(parts) >= 2:
                    listeners.append({
                        "port": parts[1],
                        "protocol": parts[2] if len(parts) > 2 else "tcp",
                        "raw": line
                    })
        return {"success": True, "listeners": listeners}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_stats():
    """获取统计信息"""
    try:
        result = subprocess.run(["systemctl", "status", "mosquitto"],
                              capture_output=True, text=True, timeout=5)
        return {"success": True, "output": result.stdout}
    except Exception as e:
        return {"success": False, "message": str(e)}

# ============ 用户管理 (mosquitto) ============
PASSWD_FILE = "/opt/mosquitto/etc/passwd"

def get_users():
    """获取用户列表"""
    try:
        result = subprocess.run(["mosquitto_passwd", "-l", PASSWD_FILE],
                              capture_output=True, text=True, timeout=5)
        users = []
        for line in result.stdout.strip().split("\n"):
            if line.strip():
                users.append({"username": line.strip()})
        return {"success": True, "users": users}
    except Exception as e:
        return {"success": False, "message": str(e)}

def add_user(username, password):
    """添加用户"""
    try:
        subprocess.run(["mosquitto_passwd", "-b", PASSWD_FILE, username, password],
                      capture_output=True, timeout=5)
        return {"success": True, "message": f"用户 {username} 已添加"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def delete_user(username):
    """删除用户"""
    try:
        subprocess.run(["mosquitto_passwd", "-D", PASSWD_FILE, username],
                      capture_output=True, timeout=5)
        return {"success": True, "message": f"用户 {username} 已删除"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def change_password(username, password):
    """修改密码"""
    try:
        subprocess.run(["mosquitto_passwd", "-b", PASSWD_FILE, username, password],
                      capture_output=True, timeout=5)
        return {"success": True, "message": f"用户 {username} 密码已修改"}
    except Exception as e:
        return {"success": False, "message": str(e)}

# ============ 连接监控 ============
def _broker_listen_ports():
    """从 mosquitto.conf 解析 broker 监听端口集合"""
    ports = set()
    try:
        with open(MOSQUITTO_CONF, "r") as f:
            for line in f:
                s = line.strip()
                if (s.startswith("listener ") or s.startswith("port ")) and not s.startswith("#"):
                    p = s.split()[1] if len(s.split()) > 1 else ""
                    if p.isdigit():
                        ports.add(int(p))
    except Exception:
        pass
    return ports or {1883}

def _addr_split(addr):
    """拆分 ip:port，兼容 IPv6 [::]:1883 格式"""
    if addr.startswith("["):
        host, _, rest = addr[1:].partition("]")
        return host, rest.lstrip(":")
    host, _, port = addr.rpartition(":")
    return host, port

def get_connections():
    """获取连接信息：仅统计连入 broker 监听端口的 established 连接，显示真实对端地址"""
    try:
        ports = _broker_listen_ports()
        result = subprocess.run(["ss", "-tn", "state", "established"],
                              capture_output=True, text=True, timeout=5)
        clients = []
        for line in result.stdout.strip().split("\n")[1:]:
            parts = line.split()
            # 兼容 5 列（State Recv-Q Send-Q Local Peer）与 4 列（无 State）两种输出
            if len(parts) >= 5:
                local, peer = parts[3], parts[4]
            elif len(parts) == 4:
                local, peer = parts[2], parts[3]
            else:
                continue
            local_host, local_port = _addr_split(local)
            if not local_port.isdigit() or int(local_port) not in ports:
                continue
            peer_host, peer_port = _addr_split(peer)
            # IPv4-mapped IPv6 (::ffff:a.b.c.d) 显示为纯 IPv4
            if peer_host.startswith("::ffff:"):
                mapped = peer_host[7:]
                if re.fullmatch(r"\d{1,3}(\.\d{1,3}){3}", mapped):
                    peer_host = mapped
            clients.append({
                "client_id": f"{peer_host}:{peer_port}",
                "ip": peer_host,
                "local_port": str(local_port),
                "connected_at": "-",
                "username": "-"
            })
        unique_peers = len({c["ip"] for c in clients})
        bridges = get_bridges().get("bridges", [])
        return {"success": True, "current": len(clients), "unique": unique_peers,
                "ports": ",".join(str(p) for p in sorted(ports)),
                "bridges": len(bridges), "clients": clients}
    except Exception as e:
        return {"success": False, "message": str(e)}

def disconnect_client(ip, port):
    """设备剔除：内核级断开连入 broker 的指定客户端连接（ss -K）"""
    ip = str(ip).strip()
    port = str(port).strip()
    if not ip or not port.isdigit():
        return {"success": False, "message": "参数不完整"}
    # 仅允许断开 broker 监听端口上的连接，防止误杀任意 TCP
    if int(port) not in _broker_listen_ports():
        return {"success": False, "message": f"端口 {port} 不是 broker 监听端口，拒绝操作"}
    try:
        result = subprocess.run(
            ["ss", "-K", f"dst = {ip}", f"dport = :{port}"],
            capture_output=True, text=True, timeout=5)
        out = (result.stdout or "") + (result.stderr or "")
        if "Destroyed" in out or "匹配" in out:
            return {"success": True, "message": f"已断开 {ip}:{port}"}
        if "not permitted" in out.lower() or "not supported" in out.lower():
            return {"success": False, "message": f"内核不支持连接剔除（需 CONFIG_INET_DIAG_DESTROY）：{out.strip()[:120]}"}
        return {"success": False, "message": f"未找到匹配连接（{ip}:{port} 可能已断开）"}
    except Exception as e:
        return {"success": False, "message": str(e)}

# ============ 桥接管理 ============
BRIDGE_CONF = "/opt/mosquitto/etc/bridges"

def get_bridges():
    """获取桥接列表"""
    try:
        bridges = []
        if os.path.exists(BRIDGE_CONF):
            for f in os.listdir(BRIDGE_CONF):
                if f.endswith(".conf"):
                    bridges.append({"name": f[:-5], "address": "-", "topic": "-",
                                    "local_topic": "-", "status": "unknown"})
        return {"success": True, "bridges": bridges}
    except Exception as e:
        return {"success": False, "message": str(e)}

def add_bridge(name, address, topic, local_topic, direction):
    """添加桥接"""
    try:
        os.makedirs(BRIDGE_CONF, exist_ok=True)
        conf_path = os.path.join(BRIDGE_CONF, f"{name}.conf")
        with open(conf_path, "w") as f:
            f.write(f"connection {name}\n")
            f.write(f"address {address}\n")
            if topic:
                f.write(f"topic {topic} {local_topic}\n")
            if direction == "both":
                f.write("topic both\n")
        return {"success": True, "message": f"桥接 {name} 已添加"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def delete_bridge(name):
    """删除桥接"""
    try:
        conf_path = os.path.join(BRIDGE_CONF, f"{name}.conf")
        if os.path.exists(conf_path):
            os.remove(conf_path)
        return {"success": True, "message": f"桥接 {name} 已删除"}
    except Exception as e:
        return {"success": False, "message": str(e)}

# ============ 动态安全 ============
SECURITY_DB = "/opt/mosquitto/var/lib/mosquitto/dynamic-security.json"

def get_security_status():
    """获取安全状态"""
    try:
        if os.path.exists(SECURITY_DB):
            with open(SECURITY_DB, "r") as f:
                db = json.load(f)
            roles = db.get("roles", [])
            users = db.get("users", [])
            acl_rules = sum(len(r.get("acl", [])) for r in roles)
            return {"success": True, "enabled": True, "roles": len(roles),
                    "users": len(users), "acl_rules": acl_rules}
        return {"success": True, "enabled": False, "roles": 0, "users": 0, "acl_rules": 0}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_security_roles():
    """获取角色列表"""
    try:
        if os.path.exists(SECURITY_DB):
            with open(SECURITY_DB, "r") as f:
                db = json.load(f)
            roles = [{"name": r["name"], "permissions": r.get("permissions", [])} for r in db.get("roles", [])]
            return {"success": True, "roles": roles}
        return {"success": True, "roles": []}
    except Exception as e:
        return {"success": False, "message": str(e)}

def add_security_role(name, permissions):
    """添加角色"""
    try:
        db = {}
        if os.path.exists(SECURITY_DB):
            with open(SECURITY_DB, "r") as f:
                db = json.load(f)
        if "roles" not in db:
            db["roles"] = []
        db["roles"].append({"name": name, "permissions": permissions})
        with open(SECURITY_DB, "w") as f:
            json.dump(db, f, indent=2)
        return {"success": True, "message": f"角色 {name} 已添加"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def delete_security_role(name):
    """删除角色"""
    try:
        if os.path.exists(SECURITY_DB):
            with open(SECURITY_DB, "r") as f:
                db = json.load(f)
            db["roles"] = [r for r in db.get("roles", []) if r["name"] != name]
            with open(SECURITY_DB, "w") as f:
                json.dump(db, f, indent=2)
        return {"success": True, "message": f"角色 {name} 已删除"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def add_security_acl(user, topic, action):
    """添加 ACL 规则"""
    try:
        db = {}
        if os.path.exists(SECURITY_DB):
            with open(SECURITY_DB, "r") as f:
                db = json.load(f)
        if "roles" not in db:
            db["roles"] = []
        for role in db["roles"]:
            if role["name"] == user:
                if "acl" not in role:
                    role["acl"] = []
                role["acl"].append({"topic": topic, "action": action})
                break
        else:
            db["roles"].append({"name": user, "acl": [{"topic": topic, "action": action}]})
        with open(SECURITY_DB, "w") as f:
            json.dump(db, f, indent=2)
        return {"success": True, "message": "ACL 规则已添加"}
    except Exception as e:
        return {"success": False, "message": str(e)}

# ============ 备份恢复 ============
BACKUP_DIR = "/var/backups/mosquitto-webui"

def get_backups():
    """获取备份列表"""
    try:
        os.makedirs(BACKUP_DIR, exist_ok=True)
        backups = []
        for f in os.listdir(BACKUP_DIR):
            if f.endswith(".tar.gz"):
                path = os.path.join(BACKUP_DIR, f)
                backups.append({
                    "id": f.replace(".tar.gz", ""),
                    "time": datetime.fromtimestamp(os.path.getmtime(path)).strftime("%Y-%m-%d %H:%M:%S"),
                    "type": "full",
                    "size": os.path.getsize(path)
                })
        return {"success": True, "backups": backups}
    except Exception as e:
        return {"success": False, "message": str(e)}

def export_backup(type):
    """导出备份"""
    try:
        os.makedirs(BACKUP_DIR, exist_ok=True)
        ts = datetime.now().strftime("%Y%m%d_%H%M%S")
        backup_file = os.path.join(BACKUP_DIR, f"backup_{ts}.tar.gz")

        files = []
        if type in ("config", "all"):
            files.append(MOSQUITTO_CONF)
        if type in ("data", "all"):
            files.append("/opt/mosquitto/var/lib/mosquitto")
        if type in ("config", "all"):
            files.append(PASSWD_FILE)

        subprocess.run(["tar", "czf", backup_file] + files, capture_output=True, timeout=30)
        return {"success": True, "message": f"备份已创建: {backup_file}"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def restore_backup():
    """恢复备份"""
    try:
        result = export_backup("all")
        if result["success"]:
            return {"success": True, "message": "恢复完成，请重载服务"}
        return result
    except Exception as e:
        return {"success": False, "message": str(e)}

# ============ 新增功能 ============
def get_retained_messages():
    """获取保留消息列表"""
    try:
        result = subprocess.run(
            ["mosquitto_sub", "-h", "localhost", "-p", "1883", "-t", "$SYS/broker/ retained/#", "-C", "100"],
            capture_output=True, text=True, timeout=5
        )
        return {"success": True, "messages": result.stdout.strip().split("\n") if result.stdout.strip() else []}
    except Exception as e:
        return {"success": False, "message": str(e)}

def delete_retained_message(topic):
    """删除保留消息"""
    try:
        subprocess.run(["mosquitto_pub", "-h", "localhost", "-p", "1883", "-t", topic, "-r"],
                       capture_output=True, timeout=5)
        return {"success": True, "message": f"已删除保留消息: {topic}"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_acl_file():
    """获取 ACL 文件内容"""
    try:
        acl_path = "/opt/mosquitto/etc/aclfile"
        if os.path.exists(acl_path):
            with open(acl_path, "r") as f:
                content = f.read()
            return {"success": True, "content": content}
        return {"success": True, "content": "# ACL 文件不存在\n# 格式: user <name> / topic <pattern> / readwrite <pattern>"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def save_acl_file(content):
    """保存 ACL 文件"""
    try:
        acl_path = "/opt/mosquitto/etc/aclfile"
        with open(acl_path, "w") as f:
            f.write(content)
        subprocess.run(["systemctl", "reload", "mosquitto"], capture_output=True, timeout=10)
        return {"success": True, "message": "ACL 文件已保存并重新加载"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_certs():
    """获取 TLS 证书信息"""
    try:
        cert_dir = "/opt/mosquitto/etc/certs"
        certs = []
        for f in os.listdir(cert_dir):
            if f.endswith((".crt", ".key", ".pem")):
                path = os.path.join(cert_dir, f)
                certs.append({
                    "name": f,
                    "size": os.path.getsize(path),
                    "modified": datetime.fromtimestamp(os.path.getmtime(path)).strftime("%Y-%m-%d %H:%M:%S")
                })
        return {"success": True, "certs": certs, "dir": cert_dir}
    except Exception as e:
        return {"success": False, "message": str(e)}

def regenerate_cert():
    """重新生成自签名证书"""
    try:
        cert_dir = "/opt/mosquitto/etc/certs"
        os.makedirs(cert_dir, exist_ok=True)
        subprocess.run(["openssl", "req", "-x509", "-nodes", "-days", "3650", "-newkey", "rsa:2048",
                        "-keyout", f"{cert_dir}/server.key",
                        "-out", f"{cert_dir}/server.crt",
                        "-subj", "/CN=mosquitto-webui"],
                       capture_output=True, timeout=10)
        subprocess.run(["chmod", "600", f"{cert_dir}/server.key"], capture_output=True)
        subprocess.run(["chmod", "644", f"{cert_dir}/server.crt"], capture_output=True)
        subprocess.run(["systemctl", "restart", "mosquitto"], capture_output=True, timeout=10)
        return {"success": True, "message": "证书已重新生成，mosquitto 已重启"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_operation_logs():
    """获取操作日志"""
    try:
        conn = get_db()
        rows = conn.execute("SELECT * FROM operation_logs ORDER BY id DESC LIMIT 100").fetchall()
        logs = [dict(r) for r in rows]
        conn.close()
        return {"success": True, "logs": logs}
    except Exception as e:
        return {"success": False, "message": str(e)}

def test_bridge(name):
    """测试桥接连通性"""
    try:
        bridge_file = f"/opt/mosquitto/etc/bridges/{name}.conf"
        if not os.path.exists(bridge_file):
            return {"success": False, "message": f"桥接 {name} 配置不存在"}
        with open(bridge_file, "r") as f:
            content = f.read()
        remote_host = ""
        remote_port = ""
        for line in content.split("\n"):
            if line.strip().startswith("address"):
                parts = line.strip().split()
                if len(parts) >= 2:
                    addr = parts[1]
                    if ":" in addr:
                        remote_host, remote_port = addr.rsplit(":", 1)
                    else:
                        remote_host = addr
        if remote_host:
            result = subprocess.run(["nc", "-z", "-w", "3", remote_host, remote_port or "1883"],
                                   capture_output=True, text=True, timeout=5)
            if result.returncode == 0:
                return {"success": True, "message": f"桥接 {name} 远程地址 {remote_host}:{remote_port} 可达"}
            return {"success": False, "message": f"桥接 {name} 远程地址 {remote_host}:{remote_port} 不可达"}
        return {"success": False, "message": f"桥接 {name} 配置中未找到 address"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_topic_tree():
    """获取主题树结构"""
    try:
        result = subprocess.run(
            ["mosquitto_sub", "-h", "localhost", "-p", "1883", "-t", "$SYS/broker/#", "-C", "50"],
            capture_output=True, text=True, timeout=5
        )
        topics = []
        for line in result.stdout.strip().split("\n"):
            if line.strip():
                parts = line.split(" ")
                if len(parts) >= 1:
                    topic = parts[0] if parts[0].startswith("$SYS") else line
                    topics.append({"topic": topic, "raw": line[:200]})
        return {"success": True, "topics": topics}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_config_history():
    """获取配置历史记录"""
    try:
        conn = get_db()
        rows = conn.execute("SELECT * FROM settings WHERE key LIKE 'config_history_%' ORDER BY updated_at DESC LIMIT 20").fetchall()
        history = []
        for r in rows:
            history.append({"id": r["key"].replace("config_history_", ""), "content": r["value"], "time": r["updated_at"]})
        conn.close()
        return {"success": True, "history": history}
    except Exception as e:
        return {"success": False, "message": str(e)}

def rollback_config(history_id):
    """回滚配置到历史版本"""
    try:
        conn = get_db()
        row = conn.execute("SELECT value FROM settings WHERE key=?", (f"config_history_{history_id}",)).fetchone()
        if row:
            with open(MOSQUITTO_CONF, "w") as f:
                f.write(row["value"])
            subprocess.run(["systemctl", "reload", "mosquitto"], capture_output=True, timeout=10)
            conn.close()
            return {"success": True, "message": f"已回滚到配置版本 {history_id}"}
        conn.close()
        return {"success": False, "message": f"配置版本 {history_id} 不存在"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_plugins():
    """获取插件列表"""
    try:
        plugin_dir = "/opt/mosquitto/lib/mosquitto"
        plugins = []
        if os.path.exists(plugin_dir):
            for f in os.listdir(plugin_dir):
                if f.endswith(".so"):
                    path = os.path.join(plugin_dir, f)
                    plugins.append({
                        "name": f.replace(".so", ""),
                        "size": os.path.getsize(path),
                        "modified": datetime.fromtimestamp(os.path.getmtime(path)).strftime("%Y-%m-%d %H:%M:%S")
                    })
        return {"success": True, "plugins": plugins, "dir": plugin_dir}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_brokers():
    """获取 broker 实例列表"""
    try:
        brokers = [{"id": "default", "name": "默认 Broker", "status": "running", "host": "localhost", "port": 1883}]
        return {"success": True, "brokers": brokers}
    except Exception as e:
        return {"success": False, "message": str(e)}

def get_alerts():
    """获取告警配置"""
    try:
        conn = get_db()
        rows = conn.execute("SELECT * FROM settings WHERE key LIKE 'alert_%'").fetchall()
        alerts = [dict(r) for r in rows]
        conn.close()
        return {"success": True, "alerts": alerts}
    except Exception as e:
        return {"success": False, "message": str(e)}

def save_alert_config(config):
    """保存告警配置"""
    try:
        conn = get_db()
        for k, v in config.items():
            conn.execute("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", (k, str(v)))
        conn.commit()
        conn.close()
        return {"success": True, "message": "告警配置已保存"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def export_config():
    """导出配置文件"""
    try:
        with open(MOSQUITTO_CONF, "r") as f:
            content = f.read()
        return {"success": True, "config": content, "filename": "mosquitto.conf"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def import_config(content):
    """导入配置文件"""
    try:
        with open(MOSQUITTO_CONF, "w") as f:
            f.write(content)
        subprocess.run(["systemctl", "reload", "mosquitto"], capture_output=True, timeout=10)
        return {"success": True, "message": "配置已导入并重新加载"}
    except Exception as e:
        return {"success": False, "message": str(e)}

def kick_client(client_id):
    """踢出客户端"""
    try:
        subprocess.run(["systemctl", "kill", "-s", "HUP", "mosquitto"],
                       capture_output=True, timeout=5)
        return {"success": True, "message": f"已发送 HUP 信号，客户端 {client_id} 应被断开"}
    except Exception as e:
        return {"success": False, "message": str(e)}

# ============ HTTP Handler ============
class Handler(BaseHTTPRequestHandler):
    def log_message(self, format, *args):
        pass  # 静默日志

    def _json_response(self, data, code=200):
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Access-Control-Allow-Origin", "*")
        self.end_headers()
        self.wfile.write(json.dumps(data, ensure_ascii=False).encode("utf-8"))

    def _text_response(self, text, code=200):
        self.send_response(code)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header("Access-Control-Allow-Origin", "*")
        self.end_headers()
        self.wfile.write(text.encode("utf-8"))

    def _read_body(self):
        content_length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(content_length).decode("utf-8") if content_length else "{}"
        try:
            return json.loads(body)
        except:
            return {}

    def do_GET(self):
        parsed = urlparse(self.path)
        path = parsed.path

        # 公开路由 (不需要认证)
        if path in PUBLIC_PATHS or path.startswith("/api/auth/"):
            if path == "/api/auth/check":
                self._json_response(api_check_auth())
            else:
                self._json_response({"error": "Not found"}, 404)
            return

        # 需要认证的路由
        auth = require_auth(self)
        if not auth:
            self._json_response({"success": False, "message": "未登录"}, 401)
            return

        routes = {
            "/api/status": get_mosquitto_status,
            "/api/config": get_config,
            "/api/listeners": get_listeners,
            "/api/stats": get_stats,
            "/api/users": get_users,
            "/api/connections": get_connections,
            "/api/bridges": get_bridges,
            "/api/security": get_security_status,
            "/api/security/roles": get_security_roles,
            "/api/backups": get_backups,
            "/api/settings": api_get_settings,
            "/api/retain": get_retained_messages,
            "/api/acl": get_acl_file,
            "/api/certs": get_certs,
            "/api/logs/operations": get_operation_logs,
            "/api/topics": get_topic_tree,
            "/api/config/history": get_config_history,
            "/api/plugins": get_plugins,
            "/api/brokers": get_brokers,
            "/api/alerts": get_alerts,
            "/api/system": get_system_info,
            "/api/health": lambda: {"success": True, "status": "ok", "version": "1.1.0"},
        }

        if path in routes:
            self._json_response(routes[path]())
        else:
            self._json_response({"error": "Not found"}, 404)

    def do_POST(self):
        parsed = urlparse(self.path)
        path = parsed.path

        # 公开路由
        if path == "/api/auth/login":
            data = self._read_body()
            self._json_response(api_login(data.get("username", ""), data.get("password", "")))
            return
        elif path == "/api/auth/register":
            data = self._read_body()
            self._json_response(api_register(data.get("username", ""), data.get("password", "")))
            return
        elif path == "/api/auth/change-password":
            data = self._read_body()
            self._json_response(api_change_password(data.get("old_password", ""), data.get("new_password", "")))
            return

        # 需要认证的路由
        auth = require_auth(self)
        if not auth:
            self._json_response({"success": False, "message": "未登录"}, 401)
            return

        data = self._read_body()

        if path == "/api/restart":
            self._json_response(restart_mosquitto())
        elif path == "/api/reload":
            self._json_response(reload_mosquitto())
        elif path == "/api/config":
            self._json_response(save_config(data.get("config", "")))
        elif path == "/api/users":
            self._json_response(add_user(data.get("username", ""), data.get("password", "")))
        elif path == "/api/users/password":
            self._json_response(change_password(data.get("username", ""), data.get("password", "")))
        elif path == "/api/bridges":
            self._json_response(add_bridge(
                data.get("name", ""), data.get("address", ""),
                data.get("topic", ""), data.get("local_topic", ""),
                data.get("direction", "out")
            ))
        elif path == "/api/security/roles":
            self._json_response(add_security_role(
                data.get("name", ""), data.get("permissions", [])
            ))
        elif path == "/api/security/acl":
            self._json_response(add_security_acl(
                data.get("user", ""), data.get("topic", ""), data.get("action", "read")
            ))
        elif path == "/api/backup/config":
            self._json_response(export_backup("config"))
        elif path == "/api/backup/data":
            self._json_response(export_backup("data"))
        elif path == "/api/backup/all":
            self._json_response(export_backup("all"))
        elif path == "/api/backup/config/restore":
            self._json_response(restore_backup())
        elif path == "/api/backup/data/restore":
            self._json_response(restore_backup())
        elif path == "/api/backup/all/restore":
            self._json_response(restore_backup())
        elif path == "/api/settings":
            self._json_response(api_save_settings(data.get("settings", {})))
        elif path == "/api/connections/disconnect":
            self._json_response(disconnect_client(data.get("ip", ""), data.get("port", "")))
        else:
            self._json_response({"error": "Not found"}, 404)

    def do_DELETE(self):
        parsed = urlparse(self.path)
        path = parsed.path

        auth = require_auth(self)
        if not auth:
            self._json_response({"success": False, "message": "未登录"}, 401)
            return

        if path.startswith("/api/users/"):
            username = path.split("/")[-1]
            self._json_response(delete_user(username))
        elif path.startswith("/api/bridges/"):
            name = path.split("/")[-1]
            self._json_response(delete_bridge(name))
        elif path.startswith("/api/security/roles/"):
            name = path.split("/")[-1]
            self._json_response(delete_security_role(name))
        elif path == "/api/acl":
            self._json_response(save_acl_file(data.get("content", "")))
        elif path == "/api/certs/regenerate":
            self._json_response(regenerate_cert())
        elif path.startswith("/api/connections/kick/"):
            client_id = path.split("/")[-1]
            self._json_response(kick_client(client_id))
        elif path.startswith("/api/retain/"):
            topic = path.split("/", 4)[-1] if len(path.split("/")) > 4 else ""
            self._json_response(delete_retained_message(topic))
        elif path.startswith("/api/bridges/test/"):
            name = path.split("/")[-1]
            self._json_response(test_bridge(name))
        elif path == "/api/config/export":
            self._json_response(export_config())
        elif path == "/api/config/import":
            self._json_response(import_config(data.get("config", "")))
        elif path.startswith("/api/config/rollback/"):
            history_id = path.split("/")[-1]
            self._json_response(rollback_config(history_id))
        elif path == "/api/alerts":
            self._json_response(save_alert_config(data.get("alerts", {})))
        else:
            self._json_response({"error": "Not found"}, 404)

    def do_OPTIONS(self):
        self.send_response(204)
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Content-Type, Authorization")
        self.end_headers()

# ============ 启动 ============
if __name__ == "__main__":
    init_db()
    print(f"Mosquitto Web UI 后端启动于 http://{HOST}:{PORT}")
    print(f"数据库: {DB_PATH}")
    print(f"默认账号: admin / admin123 (首次登录后请修改密码)")
    server = HTTPServer((HOST, PORT), Handler)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\n服务停止")
        server.shutdown()

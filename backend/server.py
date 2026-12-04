#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Mosquitto Web UI 后端服务
提供 REST API 供前端控制面板调用
"""
import os
import json
import subprocess
import socket
import time
import threading
from http.server import HTTPServer, BaseHTTPRequestHandler
from urllib.parse import urlparse, parse_qs
from datetime import datetime

# ============ 配置 ============
HOST = "0.0.0.0"
PORT = 8080
MOSQUITTO_CONF = "/etc/mosquitto/mosquitto.conf"
MOSQUITTO_BIN = "/usr/local/sbin/mosquitto"
MOSQUITTO_PID_FILE = "/var/run/mosquitto/mosquitto.pid"

# 订阅的 MQTT 客户端 (用于实时消息转发)
mqtt_clients = []
mqtt_lock = threading.Lock()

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

def get_connections():
    """获取连接信息"""
    try:
        result = subprocess.run([MOSQUITTO_BIN, "-h"], capture_output=True, text=True, timeout=5)
        return {"success": True, "help": result.stdout}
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

def get_subscriptions():
    """获取订阅信息 (来自 mosquitto_sub 输出)"""
    return {"success": True, "subscriptions": []}

def get_stats():
    """获取统计信息"""
    try:
        result = subprocess.run(["systemctl", "status", "mosquitto"],
                              capture_output=True, text=True, timeout=5)
        return {"success": True, "output": result.stdout}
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

    def do_GET(self):
        parsed = urlparse(self.path)
        path = parsed.path
        params = parse_qs(parsed.query)

        routes = {
            "/api/status": get_mosquitto_status,
            "/api/config": get_config,
            "/api/listeners": get_listeners,
            "/api/subscriptions": get_subscriptions,
            "/api/stats": get_stats,
        }

        if path in routes:
            self._json_response(routes[path]())
        elif path == "/api/ws/clients":
            self._json_response({"clients": []})
        else:
            self._json_response({"error": "Not found"}, 404)

    def do_POST(self):
        parsed = urlparse(self.path)
        path = parsed.path

        content_length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(content_length).decode("utf-8") if content_length else "{}"
        try:
            data = json.loads(body)
        except:
            data = {}

        if path == "/api/restart":
            self._json_response(restart_mosquitto())
        elif path == "/api/reload":
            self._json_response(reload_mosquitto())
        elif path == "/api/config":
            self._json_response(save_config(data.get("config", "")))
        else:
            self._json_response({"error": "Not found"}, 404)

    def do_OPTIONS(self):
        self.send_response(204)
        self.send_header("Access-Control-Allow-Origin", "*")
        self.send_header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Content-Type")
        self.end_headers()

# ============ 启动 ============
if __name__ == "__main__":
    print(f"Mosquitto Web UI 后端启动于 http://{HOST}:{PORT}")
    server = HTTPServer((HOST, PORT), Handler)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\n服务停止")
        server.shutdown()

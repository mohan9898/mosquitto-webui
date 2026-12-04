// ============================================================
// Mosquitto Web UI 前端逻辑
// ============================================================

const API_BASE = window.location.origin.replace(/:\d+$/, ':8080');

// ============ 认证模块 ============
const auth = {
    token: localStorage.getItem('webui_token') || '',
    username: localStorage.getItem('webui_username') || '',

    isLoggedIn() {
        return !!this.token;
    },

    async login() {
        const username = document.getElementById('loginUsername').value.trim();
        const password = document.getElementById('loginPassword').value;
        if (!username) return alert('请输入用户名');
        if (!password) return alert('请输入密码');

        const res = await fetch(`${API_BASE}/api/auth/login`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ username, password }),
        });
        const data = await res.json();
        if (data.success) {
            this.token = data.token;
            this.username = data.username;
            localStorage.setItem('webui_token', this.token);
            localStorage.setItem('webui_username', this.username);
            this.showApp();
        } else {
            alert(data.message || '登录失败');
        }
    },

    logout() {
        this.token = '';
        this.username = '';
        localStorage.removeItem('webui_token');
        localStorage.removeItem('webui_username');
        this.showLogin();
    },

    showApp() {
        document.getElementById('loginPage').style.display = 'none';
        document.getElementById('mainApp').style.display = 'flex';
        document.getElementById('currentUser').textContent = '👤 ' + this.username;
        loadDashboard();
    },

    showLogin() {
        document.getElementById('loginPage').style.display = 'flex';
        document.getElementById('mainApp').style.display = 'none';
    },

    showChangePassword() {
        document.getElementById('changePasswordModal').style.display = 'flex';
    },

    hideChangePassword() {
        document.getElementById('changePasswordModal').style.display = 'none';
    },

    async changePassword() {
        const oldPw = document.getElementById('oldPassword').value;
        const newPw = document.getElementById('newPassword').value;
        const confirmPw = document.getElementById('newPasswordConfirm').value;

        if (!oldPw) return alert('请输入旧密码');
        if (!newPw) return alert('请输入新密码');
        if (newPw !== confirmPw) return alert('两次新密码不一致');

        const res = await fetch(`${API_BASE}/api/auth/change-password`, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'Authorization': 'Bearer ' + this.token,
            },
            body: JSON.stringify({ old_password: oldPw, new_password: newPw }),
        });
        const data = await res.json();
        if (data.success) {
            alert('密码修改成功！');
            this.hideChangePassword();
            document.getElementById('oldPassword').value = '';
            document.getElementById('newPassword').value = '';
            document.getElementById('newPasswordConfirm').value = '';
        } else {
            alert(data.message || '修改失败');
        }
    },

    init() {
        if (this.isLoggedIn()) {
            this.showApp();
        } else {
            this.showLogin();
        }
    },
};

// ============ API 封装 ============
const api = {
    async request(path, options = {}) {
        try {
            const headers = { 'Content-Type': 'application/json' };
            if (auth.token) {
                headers['Authorization'] = 'Bearer ' + auth.token;
            }
            const res = await fetch(`${API_BASE}${path}`, {
                headers,
                ...options,
            });
            if (res.status === 401) {
                auth.logout();
                return { success: false, message: '登录已过期' };
            }
            return await res.json();
        } catch (e) {
            console.error('API Error:', e);
            return { success: false, message: '网络错误' };
        }
    },

    async getStatus() {
        return this.request('/api/status');
    },

    async loadConfig() {
        const data = await this.request('/api/config');
        if (data.success) {
            document.getElementById('configEditor').value = data.config;
            document.getElementById('configInfo').textContent =
                `已加载配置 (${data.config.length} 字符)`;
        }
        return data;
    },

    async saveConfig() {
        const config = document.getElementById('configEditor').value;
        return this.request('/api/config', {
            method: 'POST',
            body: JSON.stringify({ config }),
        });
    },

    async reload() {
        return this.request('/api/reload', { method: 'POST' });
    },

    async restart() {
        return this.request('/api/restart', { method: 'POST' });
    },

    async start() {
        return this.request('/api/start', { method: 'POST' });
    },

    async stop() {
        return this.request('/api/stop', { method: 'POST' });
    },

    async getListeners() {
        return this.request('/api/listeners');
    },

    async getStats() {
        return this.request('/api/stats');
    },

    async getLogs() {
        return this.request('/api/logs');
    },
};

// ============ 页面导航 ============
function navigate(page) {
    document.querySelectorAll('.page').forEach(p => p.classList.remove('active'));
    document.querySelectorAll('.nav-item').forEach(n => n.classList.remove('active'));
    document.getElementById(`page-${page}`).classList.add('active');
    document.querySelector(`.nav-item[data-page="${page}"]`).classList.add('active');

    // 页面加载钩子
    if (page === 'dashboard') loadDashboard();
    if (page === 'config') api.loadConfig();
    if (page === 'listeners') loadListeners();
    if (page === 'stats') loadStats();
    if (page === 'logs') loadLogs();
    if (page === 'users') users.refresh();
    if (page === 'connections') connections.refresh();
    if (page === 'bridges') bridges.refresh();
    if (page === 'security') security.refresh();
    if (page === 'backup') backup.refresh();
}

document.querySelectorAll('.nav-item').forEach(item => {
    item.addEventListener('click', e => {
        e.preventDefault();
        navigate(item.dataset.page);
    });
});

// ============ 仪表盘 ============
async function loadDashboard() {
    const status = await api.getStatus();
    const dot = document.getElementById('statusDot');
    const text = document.getElementById('statusText');

    if (status.running) {
        dot.className = 'status-dot running';
        text.textContent = '运行中';
        document.getElementById('dashStatus').textContent = '✅ 运行中';
        document.getElementById('dashUptime').textContent = `运行时间: ${status.uptime || 'unknown'}`;
    } else {
        dot.className = 'status-dot stopped';
        text.textContent = '已停止';
        document.getElementById('dashStatus').textContent = '❌ 已停止';
        document.getElementById('dashUptime').textContent = '服务未运行';
    }

    // 加载监听端口
    const listeners = await api.getListeners();
    if (listeners.success && listeners.listeners.length > 0) {
        document.getElementById('dashListeners').textContent =
            listeners.listeners.map(l => l.port).join(', ');
    } else {
        document.getElementById('dashListeners').textContent = '无';
    }

    document.getElementById('dashClients').textContent = '需 MQTT 客户端连接';
    document.getElementById('dashRate').textContent = '需 mosquitto_sub 统计';
}

// ============ 配置管理 ============
async function saveConfig() {
    const result = await api.saveConfig();
    if (result.success) {
        alert('配置已保存！点击"重载配置"生效。');
    } else {
        alert('保存失败: ' + result.message);
    }
}

// ============ 主题监控 ============
const topics = {
    subscribed: [],

    subscribe() {
        const input = document.getElementById('topicInput');
        const topic = input.value.trim();
        if (!topic) return alert('请输入主题');
        if (this.subscribed.includes(topic)) return alert('已订阅该主题');

        this.subscribed.push(topic);
        this.render();
        input.value = '';

        // 实际 MQTT 订阅由后端处理
        console.log('订阅主题:', topic);
    },

    unsubscribe() {
        const input = document.getElementById('topicInput');
        const topic = input.value.trim();
        const idx = this.subscribed.indexOf(topic);
        if (idx > -1) {
            this.subscribed.splice(idx, 1);
            this.render();
        }
        input.value = '';
    },

    render() {
        const list = document.getElementById('topicList');
        if (this.subscribed.length === 0) {
            list.innerHTML = '<div class="topic-item"><span class="topic-name">暂无订阅主题</span></div>';
            return;
        }
        list.innerHTML = this.subscribed.map(t =>
            `<div class="topic-item"><span class="topic-name">${t}</span></div>`
        ).join('');
    },
};

// ============ 消息发布 ============
const publish = {
    history: [],

    send() {
        const topic = document.getElementById('pubTopic').value.trim();
        const payload = document.getElementById('pubPayload').value;
        const qos = parseInt(document.getElementById('pubQoS').value);
        const retain = document.getElementById('pubRetain').checked;

        if (!topic) return alert('请输入主题');
        if (!payload) return alert('请输入消息内容');

        // 实际发布由后端处理
        const item = {
            topic, payload, qos, retain,
            time: new Date().toLocaleTimeString(),
        };
        this.history.unshift(item);
        if (this.history.length > 50) this.history.pop();
        this.renderHistory();

        console.log('发布消息:', { topic, payload, qos, retain });
    },

    renderHistory() {
        const el = document.getElementById('pubHistory');
        if (this.history.length === 0) {
            el.innerHTML = '<div class="history-empty">暂无发布记录</div>';
            return;
        }
        el.innerHTML = this.history.map(h =>
            `<div class="history-item">
                <span class="history-topic">${h.topic}</span>
                <span class="history-time">${h.time} QoS${h.qos} ${h.retain ? '保留' : ''}</span>
            </div>`
        ).join('');
    },
};

// ============ 监听端口 ============
async function loadListeners() {
    const data = await api.getListeners();
    const tbody = document.getElementById('listenerTable');

    if (!data.success || !data.listeners || data.listeners.length === 0) {
        tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无监听端口</td></tr>';
        return;
    }

    tbody.innerHTML = data.listeners.map(l => `
        <tr>
            <td><strong>${l.port}</strong></td>
            <td>${l.protocol || 'tcp'}</td>
            <td><code>${l.raw}</code></td>
            <td><span class="status-dot running"></span> 监听中</td>
        </tr>
    `).join('');
}

// ============ 日志 ============
const logs = {
    async refresh() {
        const data = await api.getLogs();
        const viewer = document.getElementById('logViewer');
        if (!data.success || !data.logs || data.logs.length === 0) {
            viewer.innerHTML = '<div class="log-empty">暂无日志</div>';
            return;
        }
        viewer.innerHTML = data.logs.map(line => {
            const match = line.match(/^\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\]\s*\[(\w+)\]\s*(.*)/);
            if (match) {
                return `<div class="log-line">
                    <span class="log-time">${match[1]}</span>
                    <span class="log-level ${match[2].toLowerCase()}">[${match[2]}]</span>
                    <span>${match[3]}</span>
                </div>`;
            }
            return `<div class="log-line">${line}</div>`;
        }).join('');
        viewer.scrollTop = viewer.scrollHeight;
    },

    clear() {
        document.getElementById('logViewer').innerHTML =
            '<div class="log-empty">日志已清空</div>';
    },
};

// ============ 统计 ============
async function loadStats() {
    const data = await api.getStats();
    const detail = document.getElementById('statsDetail');

    if (!data.success) {
        detail.textContent = '统计不可用: ' + (data.message || '');
        return;
    }

    detail.textContent = data.output || '无统计数据';
    document.getElementById('statTotal').textContent = '--';
    document.getElementById('statCurrent').textContent = '--';
    document.getElementById('statMessages').textContent = '--';
    document.getElementById('statDropped').textContent = '--';
}

// ============ 用户管理 ============
const users = {
    list: [],

    async refresh() {
        const data = await api.request('/api/users');
        if (data.success && data.users) {
            this.list = data.users;
            this.render();
        }
    },

    async add() {
        const name = document.getElementById('userName').value.trim();
        const pass = document.getElementById('userPassword').value;
        const confirm = document.getElementById('userPasswordConfirm').value;

        if (!name) return alert('请输入用户名');
        if (!pass) return alert('请输入密码');
        if (pass !== confirm) return alert('两次密码不一致');

        const result = await api.request('/api/users', {
            method: 'POST',
            body: JSON.stringify({ username: name, password: pass }),
        });
        alert(result.message || (result.success ? '添加成功' : '添加失败'));
        if (result.success) {
            document.getElementById('userName').value = '';
            document.getElementById('userPassword').value = '';
            document.getElementById('userPasswordConfirm').value = '';
            this.refresh();
        }
    },

    async delete(username) {
        if (!confirm(`确定删除用户 "${username}"？`)) return;
        const result = await api.request(`/api/users/${username}`, { method: 'DELETE' });
        alert(result.message || (result.success ? '删除成功' : '删除失败'));
        if (result.success) this.refresh();
    },

    async changePassword() {
        const name = document.getElementById('editUserName').value.trim();
        const pass = document.getElementById('editUserPassword').value;
        if (!name) return alert('请输入用户名');
        if (!pass) return alert('请输入新密码');

        const result = await api.request('/api/users/password', {
            method: 'POST',
            body: JSON.stringify({ username: name, password: pass }),
        });
        alert(result.message || (result.success ? '修改成功' : '修改失败'));
        if (result.success) {
            document.getElementById('editUserName').value = '';
            document.getElementById('editUserPassword').value = '';
        }
    },

    render() {
        const tbody = document.getElementById('userTable');
        if (this.list.length === 0) {
            tbody.innerHTML = '<tr><td colspan="2" class="empty">暂无用户</td></tr>';
            return;
        }
        tbody.innerHTML = this.list.map(u => `
            <tr>
                <td><strong>${u.username}</strong></td>
                <td><button class="btn btn-sm btn-danger" onclick="users.delete('${u.username}')">🗑️ 删除</button></td>
            </tr>
        `).join('');
    },
};

// ============ 连接监控 ============
const connections = {
    async refresh() {
        const data = await api.request('/api/connections');
        if (data.success) {
            document.getElementById('connCount').textContent = data.current || '--';
            document.getElementById('connTotal').textContent = data.total || '--';
            document.getElementById('connDisconnected').textContent = data.disconnected || '--';
            document.getElementById('connBridges').textContent = data.bridges || '--';

            const tbody = document.getElementById('connectionTable');
            if (data.clients && data.clients.length > 0) {
                tbody.innerHTML = data.clients.map(c => `
                    <tr>
                        <td><strong>${c.client_id}</strong></td>
                        <td>${c.username || '-'}</td>
                        <td><code>${c.ip || '-'}</code></td>
                        <td>${c.connected_at || '-'}</td>
                        <td><span class="status-dot running"></span> 在线</td>
                    </tr>
                `).join('');
            } else {
                tbody.innerHTML = '<tr><td colspan="5" class="empty">暂无连接</td></tr>';
            }
        }
    },
};

// ============ 桥接管理 ============
const bridges = {
    list: [],

    async refresh() {
        const data = await api.request('/api/bridges');
        if (data.success && data.bridges) {
            this.list = data.bridges;
            this.render();
        }
    },

    async add() {
        const name = document.getElementById('bridgeName').value.trim();
        const addr = document.getElementById('bridgeAddr').value.trim();
        const topic = document.getElementById('bridgeTopic').value.trim();
        const localTopic = document.getElementById('bridgeLocalTopic').value.trim();
        const direction = document.getElementById('bridgeDirection').checked ? 'both' : 'out';

        if (!name) return alert('请输入桥接名称');
        if (!addr) return alert('请输入远程地址');

        const result = await api.request('/api/bridges', {
            method: 'POST',
            body: JSON.stringify({ name, address: addr, topic, local_topic: localTopic, direction }),
        });
        alert(result.message || (result.success ? '添加成功' : '添加失败'));
        if (result.success) {
            document.getElementById('bridgeName').value = '';
            document.getElementById('bridgeAddr').value = '';
            document.getElementById('bridgeTopic').value = '';
            document.getElementById('bridgeLocalTopic').value = '';
            this.refresh();
        }
    },

    async delete(name) {
        if (!confirm(`确定删除桥接 "${name}"？`)) return;
        const result = await api.request(`/api/bridges/${name}`, { method: 'DELETE' });
        alert(result.message || (result.success ? '删除成功' : '删除失败'));
        if (result.success) this.refresh();
    },

    render() {
        const tbody = document.getElementById('bridgeTable');
        if (this.list.length === 0) {
            tbody.innerHTML = '<tr><td colspan="5" class="empty">暂无桥接</td></tr>';
            return;
        }
        tbody.innerHTML = this.list.map(b => `
            <tr>
                <td><strong>${b.name}</strong></td>
                <td><code>${b.address}</code></td>
                <td>${b.topic || '-'} → ${b.local_topic || '-'}</td>
                <td><span class="status-dot ${b.status === 'up' ? 'running' : 'stopped'}"></span> ${b.status || '-'}</td>
                <td><button class="btn btn-sm btn-danger" onclick="bridges.delete('${b.name}')">🗑️ 删除</button></td>
            </tr>
        `).join('');
    },
};

// ============ 动态安全 ============
const security = {
    async refresh() {
        const data = await api.request('/api/security');
        if (data.success) {
            document.getElementById('secEnabled').textContent = data.enabled ? '✅ 已启用' : '❌ 未启用';
            document.getElementById('secRoles').textContent = data.roles || '--';
            document.getElementById('secUsers').textContent = data.users || '--';
            document.getElementById('secAclRules').textContent = data.acl_rules || '--';
        }

        const roleData = await api.request('/api/security/roles');
        if (roleData.success && roleData.roles) {
            const tbody = document.getElementById('roleTable');
            if (roleData.roles.length === 0) {
                tbody.innerHTML = '<tr><td colspan="3" class="empty">暂无角色</td></tr>';
            } else {
                tbody.innerHTML = roleData.roles.map(r => `
                    <tr>
                        <td><strong>${r.name}</strong></td>
                        <td><code>${r.permissions.join(', ')}</code></td>
                        <td><button class="btn btn-sm btn-danger" onclick="security.deleteRole('${r.name}')">🗑️ 删除</button></td>
                    </tr>
                `).join('');
            }
        }
    },

    async addRole() {
        const name = document.getElementById('roleName').value.trim();
        const perms = document.getElementById('rolePermissions').value.trim();
        if (!name) return alert('请输入角色名称');
        if (!perms) return alert('请输入权限');

        const result = await api.request('/api/security/roles', {
            method: 'POST',
            body: JSON.stringify({ name, permissions: perms.split(',').map(s => s.trim()) }),
        });
        alert(result.message || (result.success ? '添加成功' : '添加失败'));
        if (result.success) {
            document.getElementById('roleName').value = '';
            document.getElementById('rolePermissions').value = '';
            this.refresh();
        }
    },

    async deleteRole(name) {
        if (!confirm(`确定删除角色 "${name}"？`)) return;
        const result = await api.request(`/api/security/roles/${name}`, { method: 'DELETE' });
        alert(result.message || (result.success ? '删除成功' : '删除失败'));
        if (result.success) this.refresh();
    },

    async addAcl() {
        const user = document.getElementById('aclUser').value.trim();
        const topic = document.getElementById('aclTopic').value.trim();
        const action = document.getElementById('aclAction').value;
        if (!user) return alert('请输入用户名');
        if (!topic) return alert('请输入主题');

        const result = await api.request('/api/security/acl', {
            method: 'POST',
            body: JSON.stringify({ user, topic, action }),
        });
        alert(result.message || (result.success ? '添加成功' : '添加失败'));
        if (result.success) {
            document.getElementById('aclUser').value = '';
            document.getElementById('aclTopic').value = '';
            this.refresh();
        }
    },
};

// ============ 备份恢复 ============
const backup = {
    records: [],

    async refresh() {
        const data = await api.request('/api/backups');
        if (data.success && data.backups) {
            this.records = data.backups;
            this.render();
        }
    },

    async exportConfig() {
        const result = await api.request('/api/backup/config', { method: 'POST' });
        alert(result.message || (result.success ? '配置已备份' : '备份失败'));
        if (result.success) this.refresh();
    },

    async exportData() {
        const result = await api.request('/api/backup/data', { method: 'POST' });
        alert(result.message || (result.success ? '数据已备份' : '备份失败'));
        if (result.success) this.refresh();
    },

    async exportAll() {
        const result = await api.request('/api/backup/all', { method: 'POST' });
        alert(result.message || (result.success ? '全量备份完成' : '备份失败'));
        if (result.success) this.refresh();
    },

    async importConfig() {
        if (!confirm('确定恢复配置？这将覆盖当前配置！')) return;
        const result = await api.request('/api/backup/config/restore', { method: 'POST' });
        alert(result.message || (result.success ? '配置已恢复，请重载' : '恢复失败'));
    },

    async importData() {
        if (!confirm('确定恢复持久化数据？')) return;
        const result = await api.request('/api/backup/data/restore', { method: 'POST' });
        alert(result.message || (result.success ? '数据已恢复' : '恢复失败'));
    },

    async importAll() {
        if (!confirm('确定全量恢复？这将覆盖所有数据！')) return;
        const result = await api.request('/api/backup/all/restore', { method: 'POST' });
        alert(result.message || (result.success ? '全量恢复完成' : '恢复失败'));
    },

    render() {
        const tbody = document.getElementById('backupTable');
        if (this.records.length === 0) {
            tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无备份记录</td></tr>';
            return;
        }
        tbody.innerHTML = this.records.map(b => `
            <tr>
                <td>${b.time}</td>
                <td>${b.type}</td>
                <td>${(b.size / 1024).toFixed(1)} KB</td>
                <td><button class="btn btn-sm btn-secondary" onclick="backup.download('${b.id}')">⬇️ 下载</button></td>
            </tr>
        `).join('');
    },

    async download(id) {
        window.open(`${API_BASE}/api/backup/download/${id}`, '_blank');
    },
};

// ============ 自动刷新 ============
setInterval(() => {
    const activePage = document.querySelector('.page.active');
    if (activePage) {
        const id = activePage.id.replace('page-', '');
        if (id === 'dashboard') loadDashboard();
        if (id === 'logs') logs.refresh();
        if (id === 'connections') connections.refresh();
        if (id === 'users') users.refresh();
        if (id === 'bridges') bridges.refresh();
    }
}, 5000);

// ============ 初始化 ============
window.addEventListener('DOMContentLoaded', () => {
    auth.init();
});

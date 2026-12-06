// ============================================================

// Mosquitto Web UI 前端逻辑

// ============================================================



const API_BASE = window.location.origin;



// ============ 工具函数 ============

function escapeHtml(str) {

    if (!str) return '';

    return String(str)

        .replace(/&/g, '&amp;')

        .replace(/</g, '&lt;')

        .replace(/>/g, '&gt;')

        .replace(/"/g, '&quot;')

        .replace(/'/g, '&#039;');

}



function toast(msg, type) {

    type = type || 'info';

    let container = document.getElementById('toastContainer');

    if (!container) {

        container = document.createElement('div');

        container.id = 'toastContainer';

        container.style.cssText = 'position:fixed;top:20px;right:20px;z-index:10000;display:flex;flex-direction:column;gap:8px;';

        document.body.appendChild(container);

    }

    const el = document.createElement('div');

    el.className = `toast toast-${type}`;

    el.textContent = msg;

    el.style.cssText = `padding:12px 20px;background:rgba(10,14,26,0.95);border:1px solid var(--accent-border);font-family:var(--font-mono);font-size:13px;backdrop-filter:blur(10px);animation:toastIn 0.3s var(--ease-out);`;

    if (type === 'success') el.style.borderColor = 'var(--success)';

    if (type === 'error') el.style.borderColor = 'var(--danger)';

    container.appendChild(el);

    setTimeout(() => { el.remove(); }, 3000);

}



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

        if (refreshTimer) { clearInterval(refreshTimer); refreshTimer = null; }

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

        // 登录后从后端设置同步主题（跨浏览器生效）
        theme.syncFromServer();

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



    async get(path) {

        return this.request(path);

    },



    async post(path, body) {

        return this.request(path, {

            method: 'POST',

            body: body ? JSON.stringify(body) : undefined,

        });

    },



    async getStatus() {

        return this.request('/api/status');

    },



    async getSystemInfo() {

        return this.request('/api/system');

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

    if (page === 'retain') retain.refresh();

    if (page === 'acl') acl.load();

    if (page === 'certs') certs.refresh();

    if (page === 'logs-ops') logsOps.refresh();

    if (page === 'topic-tree') topicTree.refresh();

    if (page === 'config-history') configHistory.refresh();

    if (page === 'plugins') plugins.refresh();

    if (page === 'brokers') brokers.refresh();

    if (page === 'alerts') alerts.refresh();

    if (page === 'system') loadSystemInfo();

}



document.querySelectorAll('.nav-item').forEach(item => {

    item.addEventListener('click', e => {

        e.preventDefault();

        navigate(item.dataset.page);

    });

});



// ============ 系统信息 ============

async function loadSystemInfo() {

    const info = await api.getSystemInfo();

    if (info.hostname) document.getElementById('sysHostname').textContent = info.hostname;

    if (info.os_name) document.getElementById('sysOS').textContent = info.os_name;

    if (info.os_version) document.getElementById('sysOSVersion').textContent = info.os_version;

    if (info.kernel) document.getElementById('sysKernel').textContent = info.kernel;

    if (info.arch) document.getElementById('sysArch').textContent = info.arch;

    if (info.python_version) document.getElementById('sysPython').textContent = info.python_version;

    if (info.uptime) document.getElementById('sysUptime').textContent = info.uptime;

    if (info.mosquitto_version) document.getElementById('sysVersion').textContent = info.mosquitto_version;

}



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

    // 数值区自适应：长文本用较小字号，避免撑破卡片（展示层处理，不改数据逻辑）
    ['dashStatus', 'dashListeners', 'dashClients', 'dashRate'].forEach(function (id) {
        var el = document.getElementById(id);
        if (el) el.classList.toggle('stat-value--text', (el.textContent || '').length > 10);
    });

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

            `<div class="topic-item"><span class="topic-name">${escapeHtml(t)}</span></div>`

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

        mqttAuth.refresh();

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

                <td><strong>${escapeHtml(u.username)}</strong></td>

                <td><button class="btn btn-sm btn-danger" onclick="users.delete('${escapeHtml(u.username)}')">🗑️ 删除</button></td>

            </tr>

        `).join('');

    },

};

// ============ MQTT 客户端认证开关 ============
const mqttAuth = {
    async refresh() {
        const el = document.getElementById('mqttAuthEnabled');
        const hint = document.getElementById('mqttAuthHint');
        if (!el) return;
        try {
            const data = await api.request('/api/mqtt-auth');
            if (data.success) {
                el.checked = !!data.enabled;
                hint.textContent = data.enabled ? '已开启：设备连接需使用账号密码' : '已关闭：允许匿名连接';
            }
        } catch (e) {
            if (hint) hint.textContent = '状态读取失败';
        }
    },

    async toggle(enabled) {
        const hint = document.getElementById('mqttAuthHint');
        if (hint) hint.textContent = '正在切换…';
        try {
            const result = await api.request('/api/mqtt-auth', {
                method: 'POST',
                body: JSON.stringify({ enabled: enabled }),
            });
            if (result.success) {
                alert(result.message || '切换成功');
                if (hint) hint.textContent = enabled ? '已开启：设备连接需使用账号密码' : '已关闭：允许匿名连接';
            } else {
                if (hint) hint.textContent = '切换失败';
                alert(result.message || '切换失败');
                const el = document.getElementById('mqttAuthEnabled');
                if (el) el.checked = !enabled;
            }
        } catch (e) {
            if (hint) hint.textContent = '切换失败';
            alert('切换失败：' + e.message);
            const el = document.getElementById('mqttAuthEnabled');
            if (el) el.checked = !enabled;
        }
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

                <td><strong>${escapeHtml(b.name)}</strong></td>

                <td><code>${escapeHtml(b.address)}</code></td>

                <td>${escapeHtml(b.topic || '-')} → ${escapeHtml(b.local_topic || '-')}</td>

                <td><span class="status-dot ${b.status === 'up' ? 'running' : 'stopped'}"></span> ${escapeHtml(b.status || '-')}</td>

                <td><button class="btn btn-sm btn-danger" onclick="bridges.delete('${escapeHtml(b.name)}')">🗑️ 删除</button></td>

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

                        <td><strong>${escapeHtml(r.name)}</strong></td>

                        <td><code>${escapeHtml((r.permissions||[]).join(', '))}</code></td>

                        <td><button class="btn btn-sm btn-danger" onclick="security.deleteRole('${escapeHtml(r.name)}')">🗑️ 删除</button></td>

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



// ============ 保留消息 ============

const retain = {

    async refresh() {

        try {

            const d = await api.get('/api/retain');

            const tbody = document.getElementById('retainTable');

            if (d.success && d.messages && d.messages.length) {

                tbody.innerHTML = d.messages.map(m => `<tr><td>${escapeHtml(m)}</td><td><button class="btn btn-sm btn-danger" onclick="retain.delete('${escapeHtml(m)}')">🗑️ 删除</button></td></tr>`).join('');

            } else { tbody.innerHTML = '<tr><td colspan="2" class="empty">暂无保留消息</td></tr>'; }

        } catch(e) { document.getElementById('retainTable').innerHTML = '<tr><td colspan="2" class="empty">加载失败</td></tr>'; }

    },

    async delete(topic) {

        if (!confirm(`删除保留消息: ${topic}?`)) return;

        await api.post(`/api/retain/${topic}`, {});

        this.refresh();

    },

};



// ============ ACL 编辑 ============

const acl = {

    async load() {

        try {

            const d = await api.get('/api/acl');

            if (d.success) document.getElementById('aclEditor').value = d.content || '';

        } catch(e) { document.getElementById('aclEditor').value = '加载失败: ' + e.message; }

    },

    async save() {

        const content = document.getElementById('aclEditor').value;

        const d = await api.post('/api/acl', { content });

        toast(d.success ? 'ACL 已保存并重载' : d.message, d.success ? 'success' : 'error');

    },

};



// ============ TLS 证书 ============

const certs = {

    async refresh() {

        try {

            const d = await api.get('/api/certs');

            const tbody = document.getElementById('certTable');

            if (d.success && d.certs && d.certs.length) {

                tbody.innerHTML = d.certs.map(c => `<tr><td>${c.name}</td><td>${(c.size/1024).toFixed(1)}KB</td><td>${c.modified}</td></tr>`).join('');

            } else { tbody.innerHTML = '<tr><td colspan="3" class="empty">无证书文件</td></tr>'; }

        } catch(e) { document.getElementById('certTable').innerHTML = '<tr><td colspan="3" class="empty">加载失败</td></tr>'; }

    },

    async regenerate() {

        if (!confirm('重新生成证书将重启 mosquitto，确定？')) return;

        const d = await api.post('/api/certs/regenerate', {});

        toast(d.success ? '证书已重新生成' : d.message, d.success ? 'success' : 'error');

        this.refresh();

    },

};



// ============ 操作日志 ============

const logsOps = {

    async refresh() {

        try {

            const d = await api.get('/api/logs/operations');

            const tbody = document.getElementById('opsLogTable');

            if (d.success && d.logs && d.logs.length) {

                tbody.innerHTML = d.logs.map(l => `<tr><td>${escapeHtml(l.created_at||'')}</td><td>${escapeHtml(l.username||'')}</td><td>${escapeHtml(l.action||'')}</td><td>${escapeHtml((l.detail||'').substring(0,60))}</td></tr>`).join('');

            } else { tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无操作日志</td></tr>'; }

        } catch(e) { document.getElementById('opsLogTable').innerHTML = '<tr><td colspan="4" class="empty">加载失败</td></tr>'; }

    },

};



// ============ 主题树 ============

const topicTree = {

    async refresh() {

        try {

            const d = await api.get('/api/topics');

            const tbody = document.getElementById('topicTreeTable');

            if (d.success && d.topics && d.topics.length) {

                tbody.innerHTML = d.topics.map(t => `<tr><td style="font-family:monospace;">${escapeHtml(t.topic)}</td><td>${escapeHtml((t.raw||'').substring(0,80))}</td></tr>`).join('');

            } else { tbody.innerHTML = '<tr><td colspan="2" class="empty">暂无主题数据</td></tr>'; }

        } catch(e) { document.getElementById('topicTreeTable').innerHTML = '<tr><td colspan="2" class="empty">加载失败</td></tr>'; }

    },

};



// ============ 配置历史 ============

const configHistory = {

    async refresh() {

        try {

            const d = await api.get('/api/config/history');

            const tbody = document.getElementById('configHistoryTable');

            if (d.success && d.history && d.history.length) {

                tbody.innerHTML = d.history.map(h => `<tr><td>v${h.id}</td><td>${h.time}</td><td><button class="btn btn-sm btn-warning" onclick="configHistory.rollback('${h.id}')">⏮️ 回滚</button></td></tr>`).join('');

            } else { tbody.innerHTML = '<tr><td colspan="3" class="empty">暂无历史记录</td></tr>'; }

        } catch(e) { document.getElementById('configHistoryTable').innerHTML = '<tr><td colspan="3" class="empty">加载失败</td></tr>'; }

    },

    async rollback(id) {

        if (!confirm(`回滚到版本 v${id}?`)) return;

        const d = await api.post(`/api/config/rollback/${id}`, {});

        toast(d.success ? `已回滚到 v${id}` : d.message, d.success ? 'success' : 'error');

        this.refresh();

    },

};



// ============ 插件管理 ============

const plugins = {

    async refresh() {

        try {

            const d = await api.get('/api/plugins');

            const tbody = document.getElementById('pluginTable');

            if (d.success && d.plugins && d.plugins.length) {

                tbody.innerHTML = d.plugins.map(p => `<tr><td>${p.name}</td><td>${(p.size/1024).toFixed(1)}KB</td><td>${p.modified}</td></tr>`).join('');

            } else { tbody.innerHTML = `<tr><td colspan="3" class="empty">${d.message || '无插件'}</td></tr>`; }

        } catch(e) { document.getElementById('pluginTable').innerHTML = '<tr><td colspan="3" class="empty">加载失败</td></tr>'; }

    },

};



// ============ Broker 管理 ============

const brokers = {

    async refresh() {

        try {

            const d = await api.get('/api/brokers');

            const tbody = document.getElementById('brokerTable');

            if (d.success && d.brokers && d.brokers.length) {

                tbody.innerHTML = d.brokers.map(b => `<tr><td>${b.id}</td><td>${b.name}</td><td>${b.status}</td><td>${b.host}:${b.port}</td></tr>`).join('');

            } else { tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无 Broker</td></tr>'; }

        } catch(e) { document.getElementById('brokerTable').innerHTML = '<tr><td colspan="4" class="empty">加载失败</td></tr>'; }

    },

};



// ============ 告警通知 ============

const alerts = {

    async refresh() {

        try {

            const d = await api.get('/api/alerts');

            const display = document.getElementById('alertConfigDisplay');

            if (d.success && d.alerts && d.alerts.length) {

                display.innerHTML = d.alerts.map(a => `<div><b>${a.key}:</b> ${a.value}</div>`).join('');

            } else { display.innerHTML = '暂无告警配置'; }

        } catch(e) { document.getElementById('alertConfigDisplay').innerHTML = '加载失败'; }

    },

    async save() {

        const config = {

            'alert_email': document.getElementById('alertEmail').checked ? 'true' : 'false',

            'alert_ding': document.getElementById('alertDing').checked ? 'true' : 'false',

            'alert_webhook': document.getElementById('alertWebhook').value,

        };

        const d = await api.post('/api/alerts', { alerts: config });

        toast(d.success ? '告警配置已保存' : d.message, d.success ? 'success' : 'error');

        this.refresh();

    },

};



// ============ 配置导入导出 ============

const configIO = {

    async exportConfig() {

        try {

            const d = await api.get('/api/config/export');

            if (d.success) {

                const blob = new Blob([d.config], { type: 'text/plain' });

                const url = URL.createObjectURL(blob);

                const a = document.createElement('a');

                a.href = url; a.download = d.filename || 'mosquitto.conf';

                a.click(); URL.revokeObjectURL(url);

                toast('配置已导出', 'success');

            }

        } catch(e) { toast('导出失败: ' + e.message, 'error'); }

    },

    async importConfig() {

        const content = document.getElementById('configImportArea').value;

        if (!content.trim()) { toast('请粘贴配置内容', 'error'); return; }

        if (!confirm('导入配置将覆盖当前配置并重载，确定？')) return;

        const d = await api.post('/api/config/import', { config: content });

        toast(d.success ? '配置已导入并重载' : d.message, d.success ? 'success' : 'error');

    },

};



// ============ 自动刷新 ============

let refreshTimer = null;



function startAutoRefresh() {

    if (refreshTimer) clearInterval(refreshTimer);

    refreshTimer = setInterval(() => {

        const activePage = document.querySelector('.page.active');

        if (!activePage) return;

        const id = activePage.id.replace('page-', '');

        if (id === 'dashboard') loadDashboard();

        if (id === 'logs') logs.refresh();

        if (id === 'connections') connections.refresh();

        if (id === 'users') users.refresh();

        if (id === 'bridges') bridges.refresh();

        if (id === 'logs-ops') logsOps.refresh();

        if (id === 'topic-tree') topicTree.refresh();

        if (id === 'certs') certs.refresh();

    }, 30000); // 30秒

}



// ============ 主题引擎 ============
// 主题色/亮度可调：localStorage 即时生效 + 后端 settings 持久化（登录后同步）
// 全部颜色通过 CSS 变量派生：accent 的 rgba 家族、accent2（色相偏移）、底色三档

const theme = {

    presets: ['#2fe6a8', '#00e5ff', '#3d8bff', '#b26bff', '#ff5cf0', '#ff9d4d', '#ff5c5c', '#ffc247'],

    brightnessPresets: {
        midnight: { label: '深邃', bg: { primary: '#0a0f16', secondary: '#060a10', tertiary: '#0e1620', card: '#0a0f16', input: '#060a10' } },
        dark:     { label: '均衡', bg: { primary: '#0f1723', secondary: '#0b121c', tertiary: '#1a2532', card: '#131c28', input: '#0e1520' } },
        soft:     { label: '明亮', bg: { primary: '#16202e', secondary: '#101824', tertiary: '#202d3d', card: '#1a2636', input: '#131c29' } },
    },

    accent: localStorage.getItem('theme_accent') || '#2fe6a8',

    brightness: localStorage.getItem('theme_brightness') || 'dark',

    hexToRgb(hex) {
        hex = (hex || '').replace('#', '');
        if (hex.length === 3) hex = hex.split('').map(c => c + c).join('');
        const n = parseInt(hex, 16);
        if (isNaN(n)) return { r: 47, g: 230, b: 168 };
        return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
    },

    rgbToHex(r, g, b) {
        const h = x => Math.max(0, Math.min(255, Math.round(x))).toString(16).padStart(2, '0');
        return '#' + h(r) + h(g) + h(b);
    },

    rgbToHsl(r, g, b) {
        r /= 255; g /= 255; b /= 255;
        const max = Math.max(r, g, b), min = Math.min(r, g, b);
        const l = (max + min) / 2;
        let h = 0, s = 0;
        if (max !== min) {
            const d = max - min;
            s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
            if (max === r) h = ((g - b) / d + (g < b ? 6 : 0)) * 60;
            else if (max === g) h = ((b - r) / d + 2) * 60;
            else h = ((r - g) / d + 4) * 60;
        }
        return { h, s, l };
    },

    hslToRgb(h, s, l) {
        const f = n => {
            const k = (n + h / 30) % 12;
            const a = s * Math.min(l, 1 - l);
            const c = l - a * Math.max(-1, Math.min(k - 3, Math.min(9 - k, 1)));
            return c * 255;
        };
        return { r: f(0), g: f(8), b: f(4) };
    },

    shiftHue(hex, deg) {
        const { r, g, b } = this.hexToRgb(hex);
        const hsl = this.rgbToHsl(r, g, b);
        const out = this.hslToRgb((hsl.h + deg + 360) % 360, hsl.s, hsl.l);
        return this.rgbToHex(out.r, out.g, out.b);
    },

    lighten(hex, amt) {
        const { r, g, b } = this.hexToRgb(hex);
        const hsl = this.rgbToHsl(r, g, b);
        const out = this.hslToRgb(hsl.h, hsl.s, Math.min(0.85, hsl.l + amt));
        return this.rgbToHex(out.r, out.g, out.b);
    },

    apply(accent, brightness) {
        if (accent && /^#?[0-9a-fA-F]{3,6}$/.test(accent)) {
            this.accent = accent.startsWith('#') ? accent : '#' + accent;
        }
        if (brightness && this.brightnessPresets[brightness]) {
            this.brightness = brightness;
        }
        const a = this.accent;
        const { r, g, b } = this.hexToRgb(a);
        const a2 = this.shiftHue(a, 45);
        const { r: r2, g: g2, b: b2 } = this.hexToRgb(a2);
        const bg = this.brightnessPresets[this.brightness].bg;
        const cr = this.hexToRgb(bg.card);
        const pr = this.hexToRgb(bg.primary);
        const root = document.documentElement.style;
        // 主题色家族
        root.setProperty('--accent', a);
        root.setProperty('--accent-hover', this.lighten(a, 0.16));
        root.setProperty('--accent-dim', `rgba(${r}, ${g}, ${b}, 0.09)`);
        root.setProperty('--accent-border', `rgba(${r}, ${g}, ${b}, 0.28)`);
        root.setProperty('--accent-glow', `rgba(${r}, ${g}, ${b}, 0.42)`);
        root.setProperty('--accent-glow-strong', `rgba(${r}, ${g}, ${b}, 0.65)`);
        root.setProperty('--success', a);
        // 次强调色（色相偏移）与氛围层
        root.setProperty('--accent2', a2);
        root.setProperty('--accent2-dim', `rgba(${r2}, ${g2}, ${b2}, 0.09)`);
        root.setProperty('--accent2-border', `rgba(${r2}, ${g2}, ${b2}, 0.25)`);
        root.setProperty('--grid-line', `rgba(${r}, ${g}, ${b}, 0.05)`);
        root.setProperty('--ambient-1', `rgba(${r}, ${g}, ${b}, 0.09)`);
        root.setProperty('--ambient-2', `rgba(${r2}, ${g2}, ${b2}, 0.06)`);
        // 亮度档底色与半透明面板
        root.setProperty('--bg-primary', bg.primary);
        root.setProperty('--bg-secondary', bg.secondary);
        root.setProperty('--bg-tertiary', bg.tertiary);
        root.setProperty('--bg-card', bg.card);
        root.setProperty('--bg-input', bg.input);
        root.setProperty('--panel-1', `rgba(${cr.r}, ${cr.g}, ${cr.b}, 0.94)`);
        root.setProperty('--panel-2', `rgba(${cr.r}, ${cr.g}, ${cr.b}, 0.97)`);
        root.setProperty('--overlay', `rgba(${pr.r}, ${pr.g}, ${pr.b}, 0.72)`);
        this.refreshUI();
    },

    save() {
        localStorage.setItem('theme_accent', this.accent);
        localStorage.setItem('theme_brightness', this.brightness);
        // 持久化到后端（尽力而为：未登录或网络失败不影响本地生效）
        api.post('/api/settings', {
            settings: { theme_accent: this.accent, theme_brightness: this.brightness },
        });
    },

    async syncFromServer() {
        const d = await api.get('/api/settings');
        if (d.success && d.settings) {
            const accent = d.settings.theme_accent;
            const brightness = d.settings.theme_brightness;
            if (accent || brightness) {
                localStorage.setItem('theme_accent', accent || this.accent);
                localStorage.setItem('theme_brightness', brightness || this.brightness);
                this.apply(accent, brightness);
            }
        }
    },

    init() {
        this.apply();
        this.bind();
    },

    bind() {
        document.querySelectorAll('.theme-swatch').forEach(btn => {
            btn.addEventListener('click', () => { this.apply(btn.dataset.color); this.save(); });
        });
        const picker = document.getElementById('themeCustomColor');
        if (picker) {
            picker.addEventListener('input', e => this.apply(e.target.value));
            picker.addEventListener('change', e => { this.apply(e.target.value); this.save(); });
        }
        document.querySelectorAll('.theme-brightness .btn').forEach(btn => {
            btn.addEventListener('click', () => { this.apply(null, btn.dataset.brightness); this.save(); });
        });
        const reset = document.getElementById('themeReset');
        if (reset) {
            reset.addEventListener('click', () => { this.apply('#2fe6a8', 'dark'); this.save(); toast('已恢复默认外观', 'success'); });
        }
    },

    refreshUI() {
        document.querySelectorAll('.theme-swatch').forEach(btn => {
            btn.classList.toggle('active', btn.dataset.color.toLowerCase() === this.accent.toLowerCase());
        });
        document.querySelectorAll('.theme-brightness .btn').forEach(btn => {
            btn.classList.toggle('active', btn.dataset.brightness === this.brightness);
        });
        const val = document.getElementById('themeCurrentValue');
        if (val) val.textContent = '当前：' + this.accent.toUpperCase() + ' · ' + this.brightnessPresets[this.brightness].label;
        const picker = document.getElementById('themeCustomColor');
        if (picker && picker.value.toLowerCase() !== this.accent.toLowerCase()) picker.value = this.accent;
    },

};



// ============ 初始化 ============

window.addEventListener('DOMContentLoaded', () => {

    theme.init();

    auth.init();

    startAutoRefresh();

});


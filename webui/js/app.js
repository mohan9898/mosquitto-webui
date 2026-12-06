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
    if (type === 'warning') el.style.borderColor = '#ffb347';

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

        if (!username) return toast('请输入用户名', 'warning');

        if (!password) return toast('请输入密码', 'warning');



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

            toast(data.message || '登录失败', 'error');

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

        document.getElementById('currentUser').innerHTML = iconSvg('user') + '<span>' + escapeHtml(this.username) + '</span>';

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



        if (!oldPw) return toast('请输入旧密码', 'warning');

        if (!newPw) return toast('请输入新密码', 'warning');

        if (newPw !== confirmPw) return toast('两次新密码不一致', 'warning');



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

            toast('密码修改成功！', 'success');

            this.hideChangePassword();

            document.getElementById('oldPassword').value = '';

            document.getElementById('newPassword').value = '';

            document.getElementById('newPasswordConfirm').value = '';

        } else {

            toast(data.message || '修改失败', 'error');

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



// ============ SVG 图标库 ============
// 内联 SVG（stroke 风格），不依赖系统 emoji 字体；currentColor 继承主题色
// 静态节点用 <i data-icon="name">，动态渲染由 MutationObserver 自动填充

const ICONS = {
    dashboard: '<rect x="3" y="3" width="8" height="8" rx="1.2"/><rect x="13" y="3" width="8" height="5" rx="1.2"/><rect x="13" y="10" width="8" height="11" rx="1.2"/><rect x="3" y="13" width="8" height="8" rx="1.2"/>',
    config: '<circle cx="12" cy="12" r="3.4"/><path d="M12 2.8v2.4M12 18.8v2.4M2.8 12h2.4M18.8 12h2.4M5.4 5.4l1.7 1.7M16.9 16.9l1.7 1.7M18.6 5.4l-1.7 1.7M7.1 16.9l-1.7 1.7"/>',
    antenna: '<path d="M12 10.5V21"/><circle cx="12" cy="8" r="2"/><path d="M7.8 4.8a6.5 6.5 0 0 0 0 8.4M16.2 4.8a6.5 6.5 0 0 1 0 8.4"/>',
    send: '<path d="M21 3L3 10.5l7 3 3 7L21 3z"/><path d="M10 13.5L21 3"/>',
    plug: '<path d="M9 3v5M15 3v5"/><path d="M6.5 8h11v3a5.5 5.5 0 0 1-11 0V8z"/><path d="M12 16.5V21"/>',
    monitor: '<rect x="3" y="4" width="18" height="12" rx="1.5"/><path d="M9 20h6M12 16v4"/>',
    clipboard: '<rect x="5" y="4" width="14" height="17" rx="1.5"/><path d="M9 2.5h6v3H9z"/><path d="M8.5 10h7M8.5 13.5h7M8.5 17h4"/>',
    chart: '<path d="M5 20v-8M11 20V6M17 20v-5"/><path d="M3 20h18"/>',
    user: '<circle cx="12" cy="8" r="4"/><path d="M4.5 21c1-4 4-6 7.5-6s6.5 2 7.5 6"/>',
    link: '<path d="M9.5 14.5l5-5"/><path d="M7.5 12l-2.3 2.3a3.5 3.5 0 0 0 5 5L12.5 17"/><path d="M16.5 12l2.3-2.3a3.5 3.5 0 0 0-5-5L11.5 7"/>',
    bridge: '<circle cx="6" cy="5" r="2.2"/><circle cx="6" cy="19" r="2.2"/><circle cx="18" cy="12" r="2.2"/><path d="M6 7.2v9.6M8 12h7.8"/>',
    lock: '<rect x="5" y="11" width="14" height="10" rx="1.5"/><path d="M8 11V7.5a4 4 0 0 1 8 0V11"/><path d="M12 14.5v3"/>',
    save: '<path d="M5 3h11l5 5v13H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z"/><path d="M8 3v5h7V3"/><rect x="7.5" y="13" width="9" height="6"/>',
    pin: '<path d="M6 3h12v18l-6-4.5L6 21V3z"/>',
    shield: '<path d="M12 2.5l8 3.5v6c0 5-3.5 8.5-8 10-4.5-1.5-8-5-8-10V6l8-3.5z"/>',
    cert: '<rect x="3" y="4" width="18" height="12" rx="1.5"/><path d="M7 8.5h7M7 11.5h4"/><path d="M8 16v5l2.5-2 2.5 2v-5"/>',
    note: '<path d="M4 4a1.5 1.5 0 0 1 1.5-1.5h13A1.5 1.5 0 0 1 20 4v16a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 20V4z"/><path d="M8 8.5h8M8 12h8M8 15.5h5"/>',
    tree: '<path d="M7 6h14M7 12h14M7 18h14"/><circle cx="3.5" cy="6" r="1.3"/><circle cx="3.5" cy="12" r="1.3"/><circle cx="3.5" cy="18" r="1.3"/>',
    grid: '<rect x="4" y="4" width="7" height="7" rx="1"/><rect x="13" y="4" width="7" height="7" rx="1"/><rect x="4" y="13" width="7" height="7" rx="1"/><rect x="13" y="13" width="7" height="7" rx="1"/>',
    building: '<rect x="4" y="3" width="16" height="18" rx="1.5"/><path d="M9 7h2M13 7h2M9 11h2M13 11h2M9 15h2M13 15h2"/><path d="M10 21v-3h4v3"/>',
    bell: '<path d="M18 9a6 6 0 1 0-12 0c0 6-2.5 7-2.5 7h17S18 15 18 9z"/><path d="M10 19.5a2.2 2.2 0 0 0 4 0"/>',
    mail: '<rect x="3" y="5" width="18" height="14" rx="1.5"/><path d="M3.5 6.5L12 13l8.5-6.5"/>',
    webhook: '<circle cx="6" cy="17" r="2.5"/><circle cx="18" cy="17" r="2.5"/><circle cx="12" cy="6" r="2.5"/><path d="M10.2 7.7L7 14.5M13.8 7.7L17 14.5M8.5 17h7"/>',
    folder: '<path d="M3 6a1.5 1.5 0 0 1 1.5-1.5h5L12 7h7.5A1.5 1.5 0 0 1 21 8.5V18a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18V6z"/>',
    palette: '<circle cx="12" cy="12" r="8.5"/><circle cx="9" cy="10" r="1.1" fill="currentColor" stroke="none"/><circle cx="14" cy="8.5" r="1.1" fill="currentColor" stroke="none"/><circle cx="15.5" cy="12.5" r="1.1" fill="currentColor" stroke="none"/>',
    refresh: '<path d="M20.5 3v6h-6"/><path d="M3.5 21v-6h6"/><path d="M20 9a8.3 8.3 0 0 0-14.5-4L3.5 7"/><path d="M4 15a8.3 8.3 0 0 0 14.5 4l2-2"/>',
    rotate: '<path d="M21 12a9 9 0 1 1-9-9c2.5 0 4.8 1 6.5 2.6L21 8"/><path d="M21 2v6h-6"/>',
    stop: '<rect x="6" y="6" width="12" height="12" rx="1.5"/>',
    play: '<path d="M7 4.5l13 7.5-13 7.5V4.5z"/>',
    x: '<path d="M6 6l12 12M18 6L6 18"/>',
    'x-circle': '<circle cx="12" cy="12" r="9"/><path d="M9 9l6 6M15 9l-6 6"/>',
    'check-circle': '<circle cx="12" cy="12" r="9"/><path d="M8.5 12.5l2.5 2.5 4.5-5"/>',
    trash: '<path d="M4 7h16M9.5 7V4.5h5V7M6.5 7l1 13h9l1-13"/><path d="M10 11v5M14 11v5"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    key: '<circle cx="8" cy="15.5" r="4.5"/><path d="M11.2 12.3L20 3.5M16 7.5l3 3M13.5 10l2 2"/>',
    logout: '<path d="M9 4H5.5A1.5 1.5 0 0 0 4 5.5v13A1.5 1.5 0 0 0 5.5 20H9"/><path d="M14 16l4-4-4-4M18 12H8"/>',
    download: '<path d="M12 3v11M7.5 10.5L12 15l4.5-4.5"/><path d="M4 20h16"/>',
    upload: '<path d="M12 15V4M7.5 8.5L12 4l4.5 4.5"/><path d="M4 20h16"/>',
    moon: '<path d="M20 13.5A8.5 8.5 0 1 1 10.5 4 7 7 0 0 0 20 13.5z"/>',
    contrast: '<circle cx="12" cy="12" r="8.5"/><path d="M12 3.5a8.5 8.5 0 0 1 0 17z" fill="currentColor" stroke="none"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M4.8 4.8l1.4 1.4M17.8 17.8l1.4 1.4M19.2 4.8l-1.4 1.4M6.2 17.8l-1.4 1.4"/>',
    rewind: '<path d="M19 5.5v13L9 12l10-5.5z"/><rect x="4" y="5.5" width="2.5" height="13" rx="0.8"/>',
    archive: '<rect x="3" y="4" width="18" height="4.5" rx="1"/><path d="M5 8.5V19a1.5 1.5 0 0 0 1.5 1.5h11A1.5 1.5 0 0 0 19 19V8.5"/><path d="M10 12.5h4"/>',
    dot: '<circle cx="12" cy="12" r="3.5" fill="currentColor" stroke="none"/>',
};

function iconSvg(name) {
    const body = ICONS[name] || ICONS.dot;
    return '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" ' +
        'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + body + '</svg>';
}

function fillIcon(el) {
    el.innerHTML = iconSvg(el.dataset.icon);
    el.removeAttribute('data-icon'); // 防止 observer 重复处理
}

function hydrateIcons() {
    document.querySelectorAll('[data-icon]').forEach(fillIcon);
}

// 动态渲染（表格/列表/状态徽标）插入的 data-icon 自动填充
const iconObserver = new MutationObserver(muts => {
    for (const m of muts) {
        for (const n of m.addedNodes) {
            if (n.nodeType !== 1) continue;
            if (n.matches && n.matches('[data-icon]')) fillIcon(n);
            if (n.querySelectorAll) n.querySelectorAll('[data-icon]').forEach(fillIcon);
        }
    }
});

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

    if (page === 'logs') logs.refresh();

    if (page === 'users') users.refresh();

    if (page === 'connections') connections.refresh();

    if (page === 'bridges') bridges.refresh();

    if (page === 'security') security.refresh();

    if (page === 'backup') backup.refresh();

    if (page === 'retain') retain.refresh();

    if (page === 'acl') acl.load();
    topics.stopAutoRefresh();
    if (page === 'topics') topics.startAutoRefresh();

    if (page === 'certs') certs.refresh();

    if (page === 'logs-ops') logsOps.refresh();

    if (page === 'topic-tree') topicTree.refresh();

    if (page === 'config-history') configHistory.refresh();

    if (page === 'plugins') plugins.refresh();

    if (page === 'brokers') brokers.refresh();

    if (page === 'alerts') { alerts.refresh(); }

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

        document.getElementById('dashStatus').innerHTML = iconSvg('check-circle') + '<span> 运行中</span>';

        document.getElementById('dashUptime').textContent = `运行时间: ${status.uptime || 'unknown'}`;

    } else {

        dot.className = 'status-dot stopped';

        text.textContent = '已停止';

        document.getElementById('dashStatus').innerHTML = iconSvg('x-circle') + '<span> 已停止</span>';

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

        toast('配置已保存，点击"重载配置"生效', 'success');

    } else {

        toast('保存失败: ' + result.message, 'error');

    }

}



// ============ 主题监控 ============

const topics = {

    subscribed: [],

    timer: null,

    subscribe() {
        const input = document.getElementById('topicInput');
        const topic = input.value.trim();
        if (!topic) return toast('请输入主题', 'warning');
        if (this.subscribed.includes(topic)) return toast('已订阅该主题', 'warning');
        this.subscribed.push(topic);
        this.render();
        input.value = '';
        // 订阅由后端订阅器统一完成（全量 # 订阅），此处登记过滤条件并立即拉取匹配消息
        this.refreshMessages();
        toast('已订阅 ' + topic, 'success');
    },

    unsubscribe() {
        const input = document.getElementById('topicInput');
        const topic = input.value.trim();
        const idx = this.subscribed.indexOf(topic);
        if (idx > -1) {
            this.subscribed.splice(idx, 1);
            this.render();
            this.refreshMessages();
            toast('已取消订阅 ' + topic, 'success');
        }
        input.value = '';
    },

    refreshMessages() {
        api.get('/api/mqtt/messages').then(d => {
            if (!d.success) return;
            const el = document.getElementById('messageStream');
            if (!el) return;
            let msgs = d.messages || [];
            if (this.subscribed.length > 0) {
                msgs = msgs.filter(m => this.subscribed.some(f => mqttTopicMatch(f, m.topic)));
            }
            if (msgs.length === 0) {
                el.innerHTML = '<div class="message-empty">暂无匹配消息，等待 broker 推送...</div>';
                return;
            }
            el.innerHTML = msgs.slice(-50).reverse().map(m =>
                `<div class="message-item"><span class="message-topic">${escapeHtml(m.topic)}</span><span class="message-time">${escapeHtml(m.time)}</span><span class="message-payload">${escapeHtml(m.payload)}</span></div>`
            ).join('');
        }).catch(() => {});
    },

    startAutoRefresh() {
        this.stopAutoRefresh();
        this.refreshMessages();
        this.timer = setInterval(() => this.refreshMessages(), 3000);
    },

    stopAutoRefresh() {
        if (this.timer) { clearInterval(this.timer); this.timer = null; }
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

// 前端 MQTT 通配符匹配（# 多层，+ 单层），与后端 topicMatch 语义一致
function mqttTopicMatch(filter, topic) {
    const f = filter.split('/');
    const t = topic.split('/');
    for (let i = 0; i < f.length; i++) {
        if (f[i] === '#') return true;
        if (i >= t.length) return false;
        if (f[i] !== '+' && f[i] !== t[i]) return false;
    }
    return t.length === f.length;
}



// ============ 消息发布 ============

const publish = {

    history: [],



    async send() {
        const topic = document.getElementById('pubTopic').value.trim();
        const payload = document.getElementById('pubPayload').value;
        const qos = parseInt(document.getElementById('pubQoS').value);
        const retain = document.getElementById('pubRetain').checked;
        if (!topic) return toast('请输入主题', 'warning');
        if (!payload) return toast('请输入消息内容', 'warning');
        try {
            const d = await api.post('/api/mqtt/publish', { topic, payload, qos, retain });
            if (d.success) {
                toast('消息已发布到 ' + topic, 'success');
                const item = { topic, payload, qos, retain, time: new Date().toLocaleTimeString() };
                this.history.unshift(item);
                if (this.history.length > 50) this.history.pop();
                this.renderHistory();
            } else {
                toast(d.message || '发布失败', 'error');
            }
        } catch (e) {
            toast('发布失败: ' + e.message, 'error');
        }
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



        if (!name) return toast('请输入用户名', 'warning');

        if (!pass) return toast('请输入密码', 'warning');

        if (pass !== confirm) return toast('两次密码不一致', 'warning');



        const result = await api.request('/api/users', {

            method: 'POST',

            body: JSON.stringify({ username: name, password: pass }),

        });

        toast(result.success ? '添加成功' : (result.message || '添加失败'), result.success ? 'success' : 'error');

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

        toast(result.success ? '删除成功' : (result.message || '删除失败'), result.success ? 'success' : 'error');

        if (result.success) this.refresh();

    },



    async changePassword() {

        const name = document.getElementById('editUserName').value.trim();

        const pass = document.getElementById('editUserPassword').value;

        if (!name) return toast('请输入用户名', 'warning');

        if (!pass) return toast('请输入新密码', 'warning');



        const result = await api.request('/api/users/password', {

            method: 'POST',

            body: JSON.stringify({ username: name, password: pass }),

        });

        toast(result.success ? '修改成功' : (result.message || '修改失败'), result.success ? 'success' : 'error');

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

                <td><button class="btn btn-sm btn-danger" onclick="users.delete('${escapeHtml(u.username)}')"><i class="icon" data-icon="trash"></i>删除</button></td>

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
                toast(result.message || '切换成功', 'success');
                if (hint) hint.textContent = enabled ? '已开启：设备连接需使用账号密码' : '已关闭：允许匿名连接';
            } else {
                if (hint) hint.textContent = '切换失败';
                toast(result.message || '切换失败', 'error');
                const el = document.getElementById('mqttAuthEnabled');
                if (el) el.checked = !enabled;
            }
        } catch (e) {
            if (hint) hint.textContent = '切换失败';
            toast('切换失败：' + e.message, 'error');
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

            document.getElementById('connCount').textContent = data.current ?? '--';

            document.getElementById('connUnique').textContent = data.unique ?? '--';

            document.getElementById('connPorts').textContent = data.ports || '--';

            document.getElementById('connBridges').textContent = data.bridges ?? '--';



            const tbody = document.getElementById('connectionTable');

            if (data.clients && data.clients.length > 0) {

                tbody.innerHTML = data.clients.map(c => `

                    <tr>

                        <td><strong>${escapeHtml(c.ip || '-')}</strong></td>

                        <td><code>${escapeHtml(c.local_port || '-')}</code></td>

                        <td><span class="status-dot running"></span> 在线</td>

                        <td><button class="btn btn-sm btn-danger" onclick="connections.disconnect('${escapeHtml(c.ip || '')}', '${escapeHtml(c.local_port || '')}')">断开</button></td>

                    </tr>

                `).join('');

            } else {

                tbody.innerHTML = '<tr><td colspan="4" class="empty">暂无连接</td></tr>';

            }

        }

    },

    async disconnect(ip, port) {

        if (!confirm(`确认断开设备 ${ip}:${port} 的连接？`)) return;

        const r = await api.post('/api/connections/disconnect', { ip, port });

        toast(r.message || (r.success ? '已断开' : '操作失败'), r.success ? 'success' : 'error');

        if (r.success) this.refresh();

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



        if (!name) return toast('请输入桥接名称', 'warning');

        if (!addr) return toast('请输入远程地址', 'warning');



        const result = await api.request('/api/bridges', {

            method: 'POST',

            body: JSON.stringify({ name, address: addr, topic, local_topic: localTopic, direction }),

        });

        toast(result.success ? '添加成功' : (result.message || '添加失败'), result.success ? 'success' : 'error');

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

        toast(result.success ? '删除成功' : (result.message || '删除失败'), result.success ? 'success' : 'error');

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

                <td><button class="btn btn-sm btn-danger" onclick="bridges.delete('${escapeHtml(b.name)}')"><i class="icon" data-icon="trash"></i>删除</button></td>

            </tr>

        `).join('');

    },

};



// ============ 动态安全 ============

const security = {

    async refresh() {

        const data = await api.request('/api/security');

        if (data.success) {

            document.getElementById('secEnabled').innerHTML = data.enabled ? iconSvg('check-circle') + '<span> 已启用</span>' : iconSvg('x-circle') + '<span> 未启用</span>';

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

                        <td><button class="btn btn-sm btn-danger" onclick="security.deleteRole('${escapeHtml(r.name)}')"><i class="icon" data-icon="trash"></i>删除</button></td>

                    </tr>

                `).join('');

            }

        }

    },



    async addRole() {

        const name = document.getElementById('roleName').value.trim();

        const perms = document.getElementById('rolePermissions').value.trim();

        if (!name) return toast('请输入角色名称', 'warning');

        if (!perms) return toast('请输入权限', 'warning');



        const result = await api.request('/api/security/roles', {

            method: 'POST',

            body: JSON.stringify({ name, permissions: perms.split(',').map(s => s.trim()) }),

        });

        toast(result.success ? '添加成功' : (result.message || '添加失败'), result.success ? 'success' : 'error');

        if (result.success) {

            document.getElementById('roleName').value = '';

            document.getElementById('rolePermissions').value = '';

            this.refresh();

        }

    },



    async deleteRole(name) {

        if (!confirm(`确定删除角色 "${name}"？`)) return;

        const result = await api.request(`/api/security/roles/${name}`, { method: 'DELETE' });

        toast(result.success ? '删除成功' : (result.message || '删除失败'), result.success ? 'success' : 'error');

        if (result.success) this.refresh();

    },



    async addAcl() {

        const user = document.getElementById('aclUser').value.trim();

        const topic = document.getElementById('aclTopic').value.trim();

        const action = document.getElementById('aclAction').value;

        if (!user) return toast('请输入用户名', 'warning');

        if (!topic) return toast('请输入主题', 'warning');



        const result = await api.request('/api/security/acl', {

            method: 'POST',

            body: JSON.stringify({ user, topic, action }),

        });

        toast(result.success ? '添加成功' : (result.message || '添加失败'), result.success ? 'success' : 'error');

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

        toast(result.success ? '配置已备份' : (result.message || '备份失败'), result.success ? 'success' : 'error');

        if (result.success) this.refresh();

    },



    async exportData() {

        const result = await api.request('/api/backup/data', { method: 'POST' });

        toast(result.success ? '数据已备份' : (result.message || '备份失败'), result.success ? 'success' : 'error');

        if (result.success) this.refresh();

    },



    async exportAll() {

        const result = await api.request('/api/backup/all', { method: 'POST' });

        toast(result.success ? '全量备份完成' : (result.message || '备份失败'), result.success ? 'success' : 'error');

        if (result.success) this.refresh();

    },



    async importConfig() {

        if (!confirm('确定恢复配置？这将覆盖当前配置！')) return;

        const result = await api.request('/api/backup/config/restore', { method: 'POST' });

        toast(result.success ? '配置已恢复，请重载' : (result.message || '恢复失败'), result.success ? 'success' : 'error');

    },



    async importData() {

        if (!confirm('确定恢复持久化数据？')) return;

        const result = await api.request('/api/backup/data/restore', { method: 'POST' });

        toast(result.success ? '数据已恢复' : (result.message || '恢复失败'), result.success ? 'success' : 'error');

    },



    async importAll() {

        if (!confirm('确定全量恢复？这将覆盖所有数据！')) return;

        const result = await api.request('/api/backup/all/restore', { method: 'POST' });

        toast(result.success ? '全量恢复完成' : (result.message || '恢复失败'), result.success ? 'success' : 'error');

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

                <td><button class="btn btn-sm btn-secondary" onclick="backup.download('${b.id}')"><i class="icon" data-icon="download"></i>下载</button></td>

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

                tbody.innerHTML = d.messages.map(m => `<tr><td>${escapeHtml(m)}</td><td><button class="btn btn-sm btn-danger" onclick="retain.delete('${escapeHtml(m)}')"><i class="icon" data-icon="trash"></i>删除</button></td></tr>`).join('');

            } else { tbody.innerHTML = '<tr><td colspan="2" class="empty">暂无保留消息</td></tr>'; }

        } catch(e) { document.getElementById('retainTable').innerHTML = '<tr><td colspan="2" class="empty">加载失败</td></tr>'; }

    },

    async delete(topic) {

        if (!confirm(`删除保留消息: ${topic}?`)) return;

        const d = await api.post(`/api/retain/${topic}`, {});
        toast(d.success ? `已删除保留消息 ${topic}` : (d.message || '删除失败'), d.success ? 'success' : 'error');

        this.refresh();

    },

};



// ============ ACL 编辑 ============

const acl = {

    async load() {

        try {

            const d = await api.get('/api/acl');

            if (d.success) {

                document.getElementById('aclEditor').value = d.content || '';

            } else {

                document.getElementById('aclEditor').value = '';

                toast('ACL 加载失败: ' + (d.message || '未知错误'), 'error');

            }

        } catch(e) { document.getElementById('aclEditor').value = ''; toast('ACL 加载失败: ' + e.message, 'error'); }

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

                tbody.innerHTML = d.history.map(h => `<tr><td>v${h.id}</td><td>${h.time}</td><td><button class="btn btn-sm btn-warning" onclick="configHistory.rollback('${h.id}')"><i class="icon" data-icon="rewind"></i>回滚</button></td></tr>`).join('');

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

    _bound: false,

    // 通道卡 / Webhook 行随开关状态联动
    sync() {
        const email = document.getElementById('alertEmail');
        const ding = document.getElementById('alertDing');
        const webhookRow = document.getElementById('webhookRow');
        if (!email || !ding || !webhookRow) return;
        email.closest('.alert-channel').classList.toggle('is-on', email.checked);
        ding.closest('.alert-channel').classList.toggle('is-on', ding.checked);
        webhookRow.classList.toggle('is-disabled', !ding.checked);
        document.getElementById('webhookHint').textContent = ding.checked
            ? '钉钉群机器人的 Webhook 推送地址（必填）'
            : '开启钉钉通知后需填写此地址';
        if (!this._bound) {
            this._bound = true;
            email.addEventListener('change', () => this.sync());
            ding.addEventListener('change', () => this.sync());
        }
    },

    async refresh() {
        try {
            const d = await api.get('/api/alerts');
            const display = document.getElementById('alertConfigDisplay');
            if (d.success && d.alerts && d.alerts.length) {
                display.innerHTML = d.alerts.map(a =>
                    `<div class="kv"><span class="k">${escapeHtml(a.key)}</span><span class="v">${escapeHtml(a.value)}</span></div>`
                ).join('');
            } else {
                display.innerHTML = '<div class="empty">// 暂无告警配置 — 在上方开启通知通道并保存</div>';
            }
        } catch(e) {
            document.getElementById('alertConfigDisplay').innerHTML =
                '<div class="empty alert-terminal--err">// 加载失败: ' + escapeHtml(e.message) + '</div>';
        }
        this.sync();
    },

    async save() {
        const ding = document.getElementById('alertDing').checked;
        const webhook = document.getElementById('alertWebhook').value.trim();
        if (ding && !webhook) {
            toast('已开启钉钉通知，请先填写 Webhook URL', 'warning');
            document.getElementById('alertWebhook').focus();
            return;
        }
        const config = {
            'alert_email': document.getElementById('alertEmail').checked ? 'true' : 'false',
            'alert_ding': ding ? 'true' : 'false',
            'alert_webhook': webhook,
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

    hydrateIcons();

    iconObserver.observe(document.body, { childList: true, subtree: true });

    theme.init();

    auth.init();

    startAutoRefresh();

});


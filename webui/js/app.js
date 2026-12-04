// ============================================================
// Mosquitto Web UI 前端逻辑
// ============================================================

const API_BASE = window.location.origin.replace(/:\d+$/, ':8080');

// ============ API 封装 ============
const api = {
    async request(path, options = {}) {
        try {
            const res = await fetch(`${API_BASE}${path}`, {
                headers: { 'Content-Type': 'application/json' },
                ...options,
            });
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

// ============ 自动刷新 ============
setInterval(() => {
    const activePage = document.querySelector('.page.active');
    if (activePage) {
        const id = activePage.id.replace('page-', '');
        if (id === 'dashboard') loadDashboard();
        if (id === 'logs') logs.refresh();
    }
}, 5000);

// ============ 初始化 ============
window.addEventListener('DOMContentLoaded', () => {
    loadDashboard();
    topics.render();
    publish.renderHistory();
});

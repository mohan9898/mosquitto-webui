package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

// 补齐前端页面所需的后端能力：保留消息、ACL、TLS 证书、操作日志、主题树、
// 配置历史、插件、Broker 概览、配置导入导出。数据均来自真实运行状态，不填充假记录。

var (
	ACLFile          string // data/acl.conf，用户通过 ACL 编辑器维护
	ConfigHistoryDir string // data/config-history/，每次保存配置前的快照
	PluginDir        string // data/plugins/，可选外部插件目录
)

// newProbeClient 建立一次性 MQTT 客户端，用于探测 retained 消息或清除保留消息。
// 所有等待均有超时，避免 HTTP 请求在 broker 异常时无限阻塞。
func newProbeClient() paho.Client {
	opts := paho.NewClientOptions().
		AddBroker("tcp://127.0.0.1:1883").
		SetClientID(fmt.Sprintf("mosquitto-webui-probe-%d", time.Now().UnixNano())).
		SetAutoReconnect(false).
		SetConnectTimeout(3 * time.Second)
	// 认证开启时附加内部账号凭证，否则探针会被 broker 拒绝
	applyMQTTSubCredentials(opts)
	return paho.NewClient(opts)
}

func connectProbe(c paho.Client) error {
	token := c.Connect()
	if !token.WaitTimeout(3 * time.Second) {
		return fmt.Errorf("连接 broker 超时")
	}
	return token.Error()
}

// publishMQTTMessage 通过一次性客户端把消息发布到本地 broker。
// 全程带超时，避免 broker 异常时 HTTP 请求挂死。
func publishMQTTMessage(topic, payload string, qos byte, retain bool) map[string]interface{} {
	if topic == "" {
		return map[string]interface{}{"success": false, "message": "主题不能为空"}
	}
	c := newProbeClient()
	if err := connectProbe(c); err != nil {
		return map[string]interface{}{"success": false, "message": "连接 broker 失败: " + err.Error()}
	}
	defer c.Disconnect(250)
	token := c.Publish(topic, qos, retain, payload)
	if !token.WaitTimeout(3 * time.Second) {
		return map[string]interface{}{"success": false, "message": "发布超时"}
	}
	if err := token.Error(); err != nil {
		return map[string]interface{}{"success": false, "message": "发布失败: " + err.Error()}
	}
	return map[string]interface{}{"success": true, "message": "消息已发布"}
}

// topicMatch 按 MQTT 通配符规则匹配主题（# 匹配多层，+ 匹配单层）
func topicMatch(filter, topic string) bool {
	f := strings.Split(filter, "/")
	t := strings.Split(topic, "/")
	for i, seg := range f {
		if seg == "#" {
			return true
		}
		if i >= len(t) {
			return false
		}
		if seg != "+" && seg != t[i] {
			return false
		}
	}
	return len(t) == len(f)
}

// aclHasRules 检查 ACL 文件是否包含有效规则（非空、非注释行）。
// 空文件不启用 ACL 插件，避免匿名客户端被全部拒绝（保持默认行为不变）。
func aclHasRules() bool {
	if ACLFile == "" || !fileExists(ACLFile) {
		return false
	}
	data, err := os.ReadFile(ACLFile)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			return true
		}
	}
	return false
}

func activeConfFile() string {
	if mosqRunDir != "" {
		return filepath.Join(mosqRunDir, "mosquitto.conf")
	}
	return MosqConf
}

// ============ 操作日志 ============

func logOperation(username, action, detail string) {
	if db == nil {
		return
	}
	if username == "" {
		username = "-"
	}
	if len(detail) > 200 {
		detail = detail[:200]
	}
	if _, err := db.Exec("INSERT INTO operation_logs (username, action, detail) VALUES (?, ?, ?)", username, action, detail); err != nil {
		log.Printf("[操作日志] 写入失败: %v", err)
	}
}

// summarizePost 生成操作摘要，跳过密码/令牌/大段配置等敏感或超长字段。
func summarizePost(data map[string]interface{}) string {
	parts := []string{}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		low := strings.ToLower(k)
		if strings.Contains(low, "password") || strings.Contains(low, "token") ||
			strings.Contains(low, "secret") || low == "config" || low == "content" {
			continue
		}
		v := fmt.Sprintf("%v", data[k])
		if len(v) > 60 {
			v = v[:60] + "…"
		}
		parts = append(parts, k+"="+v)
	}
	if len(parts) == 0 {
		return ""
	}
	s := strings.Join(parts, ", ")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func getOperationLogs() map[string]interface{} {
	result := []map[string]interface{}{}
	if db == nil {
		return map[string]interface{}{"success": true, "logs": result}
	}
	rows, err := db.Query("SELECT created_at, username, action, detail FROM operation_logs ORDER BY id DESC LIMIT 200")
	if err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	defer rows.Close()
	for rows.Next() {
		var createdAt, username, action, detail string
		if rows.Scan(&createdAt, &username, &action, &detail) == nil {
			result = append(result, map[string]interface{}{
				"created_at": createdAt, "username": username, "action": action, "detail": detail,
			})
		}
	}
	return map[string]interface{}{"success": true, "logs": result}
}

// ============ 保留消息 ============

// probeRetained 通过一次性订阅 "#" 让 broker 重放全部 retained 消息。
// MQTT 协议只在订阅建立瞬间把 retained 消息带 Retained 标志推送，常驻订阅器
// 无法感知之后实时发布的保留消息，故查询时临时订阅才能拿到完整列表。
func probeRetained() ([]string, error) {
	c := newProbeClient()
	var mu sync.Mutex
	seen := map[string]bool{}
	collected := make(chan struct{})
	var once sync.Once

	if err := connectProbe(c); err != nil {
		return nil, err
	}
	defer c.Disconnect(100)

	token := c.Subscribe("#", 0, func(_ paho.Client, msg paho.Message) {
		if msg.Retained() && len(msg.Payload()) > 0 {
			mu.Lock()
			seen[msg.Topic()] = true
			mu.Unlock()
		}
	})
	if !token.WaitTimeout(3 * time.Second) {
		return nil, fmt.Errorf("订阅超时")
	}
	if token.Error() != nil {
		return nil, token.Error()
	}
	// 重放在 SUBACK 后随即到达，给一个短窗口收集完再返回
	time.AfterFunc(600*time.Millisecond, func() { once.Do(func() { close(collected) }) })
	select {
	case <-collected:
	case <-time.After(2 * time.Second):
	}

	mu.Lock()
	topics := make([]string, 0, len(seen))
	for t := range seen {
		topics = append(topics, t)
	}
	mu.Unlock()
	sort.Strings(topics)
	return topics, nil
}

func getRetainedMessages() map[string]interface{} {
	topics, err := probeRetained()
	if err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	return map[string]interface{}{"success": true, "messages": topics}
}

// deleteRetained 按 MQTT 规范向目标主题发布 retained 空消息以清除保留消息。
func deleteRetained(topic string) map[string]interface{} {
	if topic == "" {
		return map[string]interface{}{"success": false, "message": "主题不能为空"}
	}
	c := newProbeClient()
	if err := connectProbe(c); err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	defer c.Disconnect(100)
	token := c.Publish(topic, 0, true, []byte{})
	if !token.WaitTimeout(3 * time.Second) {
		return map[string]interface{}{"success": false, "message": "发布超时"}
	}
	if token.Error() != nil {
		return map[string]interface{}{"success": false, "message": token.Error().Error()}
	}
	return map[string]interface{}{"success": true, "message": "保留消息已清除: " + topic}
}

// ============ 主题树 ============

func getTopicTree() map[string]interface{} {
	latest := map[string]string{}
	for _, m := range getMQTTMessages() {
		latest[m.Topic] = m.Payload
	}
	topics := make([]string, 0, len(latest))
	for t := range latest {
		topics = append(topics, t)
	}
	sort.Strings(topics)
	rows := make([]map[string]interface{}, 0, len(topics))
	for _, t := range topics {
		rows = append(rows, map[string]interface{}{"topic": t, "raw": latest[t]})
	}
	return map[string]interface{}{"success": true, "topics": rows}
}

// ============ ACL 文件 ============

func getACL() map[string]interface{} {
	if ACLFile == "" {
		return map[string]interface{}{"success": false, "message": "ACL 路径未初始化"}
	}
	data, err := os.ReadFile(ACLFile)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]interface{}{"success": true, "content": ""}
		}
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	return map[string]interface{}{"success": true, "content": string(data)}
}

func saveACL(content string) map[string]interface{} {
	if ACLFile == "" {
		return map[string]interface{}{"success": false, "message": "ACL 路径未初始化"}
	}
	if err := os.WriteFile(ACLFile, []byte(content), 0644); err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	// ACL 插件行由 rebuildConfAuth 统一重建（含认证块与 allow_anonymous），随后热重载
	setMqttAuth(mqttAuthEnabled())
	return map[string]interface{}{"success": true, "message": "ACL 已保存，broker 已重启生效"}
}

// ============ TLS 证书 ============

func certDir() string {
	return filepath.Join(mosqRunDir, "certs")
}

func listDirFiles(dir string) ([]map[string]interface{}, string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []map[string]interface{}{}, err.Error()
	}
	files := []map[string]interface{}{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, map[string]interface{}{
			"name": e.Name(), "size": info.Size(),
			"modified": info.ModTime().Format("2006-01-02 15:04:05"),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i]["name"].(string) < files[j]["name"].(string)
	})
	return files, ""
}

func getCerts() map[string]interface{} {
	files, msg := listDirFiles(certDir())
	return map[string]interface{}{"success": true, "certs": files, "message": msg}
}

func regenerateCerts() map[string]interface{} {
	dir := certDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	certFile := filepath.Join(dir, "server.crt")
	keyFile := filepath.Join(dir, "server.key")
	if err := generateSelfSignedCert(certFile, keyFile); err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	// TLS 证书需重启才重新加载，SIGHUP 不会重读证书文件
	return restartMosquitto()
}

// ============ 配置历史 ============

// snapshotConfig 在覆盖前保存当前配置的快照，保留最近 20 份。
func snapshotConfig(confFile string) {
	if ConfigHistoryDir == "" {
		return
	}
	if err := os.MkdirAll(ConfigHistoryDir, 0755); err != nil {
		return
	}
	old, err := os.ReadFile(confFile)
	if err != nil || len(strings.TrimSpace(string(old))) == 0 {
		return
	}
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(ConfigHistoryDir, id+".conf"), old, 0644); err != nil {
		return
	}
	entries, _ := os.ReadDir(ConfigHistoryDir)
	if len(entries) > 20 {
		names := []string{}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".conf") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names[:len(names)-20] {
			os.Remove(filepath.Join(ConfigHistoryDir, n))
		}
	}
}

func getConfigHistory() map[string]interface{} {
	result := []map[string]interface{}{}
	if ConfigHistoryDir == "" {
		return map[string]interface{}{"success": true, "history": result}
	}
	entries, err := os.ReadDir(ConfigHistoryDir)
	if err != nil {
		return map[string]interface{}{"success": true, "history": result}
	}
	type item struct{ id, tm string }
	items := []item{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".conf") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".conf")
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, item{id, info.ModTime().Format("2006-01-02 15:04:05")})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].id > items[j].id })
	for _, v := range items {
		result = append(result, map[string]interface{}{"id": v.id, "time": v.tm})
	}
	return map[string]interface{}{"success": true, "history": result}
}

func rollbackConfig(id string) map[string]interface{} {
	// id 必须纯数字，防止路径穿越
	if id == "" || ConfigHistoryDir == "" {
		return map[string]interface{}{"success": false, "message": "无效的版本号"}
	}
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return map[string]interface{}{"success": false, "message": "无效的版本号"}
	}
	snap := filepath.Join(ConfigHistoryDir, id+".conf")
	data, err := os.ReadFile(snap)
	if err != nil {
		return map[string]interface{}{"success": false, "message": "版本不存在"}
	}
	confFile := activeConfFile()
	if err := os.WriteFile(confFile, data, 0644); err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	return reloadMosquitto()
}

// ============ 插件 ============

func getPlugins() map[string]interface{} {
	dirs := []string{}
	if WebuiPluginDir != "" {
		// 打包产物的官方插件目录（exe 同目录 lib/）
		if _, err := os.Stat(WebuiPluginDir); err == nil {
			dirs = append(dirs, WebuiPluginDir)
		}
	}
	if PluginDir != "" {
		dirs = append(dirs, PluginDir)
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "plugins"))
	}
	files := []map[string]interface{}{}
	scanned := false
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			scanned = true
			f, _ := listDirFiles(d)
			files = append(files, f...)
		}
	}
	msg := ""
	if !scanned {
		msg = "当前构建未启用外部插件（动态安全由内置实现）"
	} else if len(files) == 0 {
		msg = "插件目录为空"
	}
	return map[string]interface{}{"success": true, "plugins": files, "message": msg}
}

// ============ Broker 概览 ============

func getBrokers() map[string]interface{} {
	status := "stopped"
	if isMosquittoAlive() {
		status = "running"
	}
	return map[string]interface{}{"success": true, "brokers": []map[string]interface{}{{
		"id": "local", "name": "本地 Broker", "status": status,
		"host": "127.0.0.1", "port": 1883,
	}}}
}

// ============ 配置导入导出 ============

func exportConfig() map[string]interface{} {
	confFile := activeConfFile()
	data, err := os.ReadFile(confFile)
	if err != nil && MosqConf != "" {
		data, err = os.ReadFile(MosqConf)
	}
	if err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	return map[string]interface{}{"success": true, "config": string(data), "filename": "mosquitto.conf"}
}

func importConfig(content string) map[string]interface{} {
	if strings.TrimSpace(content) == "" {
		return map[string]interface{}{"success": false, "message": "配置内容不能为空"}
	}
	res := saveConfig(content)
	if ok, _ := res["success"].(bool); !ok {
		return res
	}
	return reloadMosquitto()
}

// ============ 路由分发（由 main.go 的 default 分支调用）============

func handleExtraGet(w http.ResponseWriter, r *http.Request, path string) bool {
	switch path {
	case "/api/retain":
		writeJSON(w, getRetainedMessages(), 200)
	case "/api/acl":
		writeJSON(w, getACL(), 200)
	case "/api/certs":
		writeJSON(w, getCerts(), 200)
	case "/api/logs/operations":
		writeJSON(w, getOperationLogs(), 200)
	case "/api/topics":
		writeJSON(w, getTopicTree(), 200)
	case "/api/config/history":
		writeJSON(w, getConfigHistory(), 200)
	case "/api/plugins":
		writeJSON(w, getPlugins(), 200)
	case "/api/brokers":
		writeJSON(w, getBrokers(), 200)
	case "/api/config/export":
		writeJSON(w, exportConfig(), 200)
	default:
		return false
	}
	return true
}

func handleExtraPost(w http.ResponseWriter, r *http.Request, path string, data map[string]interface{}) bool {
	switch {
	case path == "/api/acl":
		content, _ := data["content"].(string)
		writeJSON(w, saveACL(content), 200)
	case path == "/api/certs/regenerate":
		writeJSON(w, regenerateCerts(), 200)
	case path == "/api/config/import":
		content, _ := data["config"].(string)
		writeJSON(w, importConfig(content), 200)
	case strings.HasPrefix(path, "/api/retain/"):
		topic, err := url.PathUnescape(strings.TrimPrefix(path, "/api/retain/"))
		if err != nil {
			writeJSON(w, map[string]interface{}{"success": false, "message": "主题解析失败"}, 200)
			return true
		}
		writeJSON(w, deleteRetained(topic), 200)
	case strings.HasPrefix(path, "/api/config/rollback/"):
		id := strings.TrimPrefix(path, "/api/config/rollback/")
		writeJSON(w, rollbackConfig(id), 200)
	default:
		return false
	}
	return true
}

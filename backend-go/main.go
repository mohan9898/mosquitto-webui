package main

import (
	"crypto/rand"
	"crypto/rsa"

	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"

	"database/sql"

	"encoding/hex"
	"encoding/json"
	"encoding/pem"

	"fmt"

	"bufio"

	"io"

	"log"
	"math/big"

	"net"
	"net/http"

	"os"

	"os/exec"
	"os/signal"

	"path/filepath"

	"sort"

	"strconv"

	"strings"

	"sync"
	"syscall"

	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/golang-jwt/jwt/v5"

	_ "modernc.org/sqlite"
)

// ============ 配置 ============

func getEnvDefault(key, fallback string) string {

	if v := os.Getenv(key); v != "" {

		return v

	}

	return fallback

}

var (
	Host = "0.0.0.0"

	Port = 8081

	MosqConf = "/etc/mosquitto/mosquitto.conf"

	MosqBin = "/usr/local/sbin/mosquitto"

	DBPath = "" // set in main() to exe dir

	JWTSecret = getEnvDefault("JWT_SECRET", "mosquitto-webui-secret-2026-change-me")

	JWTExpireHrs = 24

	PasswdFile = "/etc/mosquitto/passwd"

	BridgeConfDir = "/etc/mosquitto/bridges"

	SecDB = "/var/lib/mosquitto/dynamic-security.json"

	BackupDir = "/var/backups/mosquitto-webui"

	// 官方插件目录（mosquitto_password_file / mosquitto_acl_file / dynamic_security 等），
	// 打包产物位于 exe 同目录 lib/ 下，运行时在此查找
	WebuiPluginDir = ""

	WebuiDir   = "" // set in main()
	mosqRunDir = "" // set in bootstrapMosquitto()

	AllowedOrigin = getEnvDefault("ALLOWED_ORIGIN", "*")
)

var db *sql.DB

// ============ SQLite 数据库 ============

func initDB() error {

	dir := filepath.Dir(DBPath)

	if err := os.MkdirAll(dir, 0755); err != nil {

		return fmt.Errorf("无法创建数据库目录: %v", err)

	}

	var err error

	db, err = sql.Open("sqlite", DBPath)

	if err != nil {

		return fmt.Errorf("无法打开数据库: %v", err)

	}

	db.SetMaxOpenConns(5) // SQLite WAL mode supports concurrent reads

	if _, err := db.Exec(`

		CREATE TABLE IF NOT EXISTS users (

			id INTEGER PRIMARY KEY AUTOINCREMENT,

			username TEXT UNIQUE NOT NULL,

			password_hash TEXT NOT NULL,

			salt TEXT NOT NULL,

			role TEXT DEFAULT 'admin',

			created_at TEXT DEFAULT (datetime('now')),

			updated_at TEXT DEFAULT (datetime('now'))

		)

	`); err != nil {

		return fmt.Errorf("创建 users 表失败: %v", err)

	}

	if _, err := db.Exec(`

		CREATE TABLE IF NOT EXISTS settings (

			key TEXT PRIMARY KEY,

			value TEXT,

			updated_at TEXT DEFAULT (datetime('now'))

		)

	`); err != nil {

		return fmt.Errorf("创建 settings 表失败: %v", err)

	}

	if _, err := db.Exec(`

		CREATE TABLE IF NOT EXISTS operation_logs (

			id INTEGER PRIMARY KEY AUTOINCREMENT,

			username TEXT,

			action TEXT,

			detail TEXT,

			created_at TEXT DEFAULT (datetime('now'))

		)

	`); err != nil {

		return fmt.Errorf("创建 operation_logs 表失败: %v", err)

	}

	// 检查是否有用户，没有则创建默认 admin

	var count int

	if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		return fmt.Errorf("查询用户表失败: %v", err)
	}

	if count == 0 {

		salt := generateSalt()

		pwHash := hashPassword("admin123", salt)

		_, err = db.Exec(

			"INSERT INTO users (username, password_hash, salt, role) VALUES (?, ?, ?, 'admin')",

			"admin", pwHash, salt)

		if err != nil {

			return fmt.Errorf("创建默认用户失败: %v", err)

		}

		fmt.Println("[DB] 数据库初始化完成，默认账号: admin / admin123")

	}

	return nil

}

// ============ 密码工具 ============

func generateSalt() string {

	b := make([]byte, 16)

	if _, err := rand.Read(b); err != nil {

		// fallback: time-based (should never happen)

		for i := range b {

			b[i] = byte(time.Now().UnixNano() >> uint(i*8))

		}

	}

	return fmt.Sprintf("%x", b)

}

func hashPassword(password, salt string) string {

	// Key stretching: iterate SHA256 10000 times to slow brute-force

	h := sha256.New()

	h.Write([]byte(password + salt))

	sum := h.Sum(nil)

	for i := 0; i < 10000; i++ {

		h.Reset()

		h.Write(sum)

		sum = h.Sum(nil)

	}

	return fmt.Sprintf("%x", sum)

}

func verifyPassword(password, salt, hash string) bool {

	return hashPassword(password, salt) == hash

}

// ============ JWT 工具 ============

func jwtEncode(payload map[string]interface{}) (string, error) {

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims(payload))

	token.Claims.(jwt.MapClaims)["exp"] = time.Now().Add(time.Duration(JWTExpireHrs) * time.Hour).Unix()

	return token.SignedString([]byte(JWTSecret))

}

func jwtDecode(tokenStr string) (jwt.MapClaims, error) {

	token, err := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {

		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {

			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])

		}

		return []byte(JWTSecret), nil

	})

	if err != nil {

		return nil, err

	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {

		return claims, nil

	}

	return nil, fmt.Errorf("invalid token")

}

// ============ 认证 ============

func requireAuth(r *http.Request) (jwt.MapClaims, bool) {

	auth := r.Header.Get("Authorization")

	if !strings.HasPrefix(auth, "Bearer ") {

		return nil, false

	}

	token := strings.TrimPrefix(auth, "Bearer ")

	claims, err := jwtDecode(token)

	if err != nil {

		return nil, false

	}

	return claims, true

}

func apiLogin(username, password string) map[string]interface{} {

	var pwHash, salt, role string

	err := db.QueryRow(

		"SELECT password_hash, salt, role FROM users WHERE username = ?", username,
	).Scan(&pwHash, &salt, &role)

	log.Printf("[LOGIN] query err=%v hash=%q salt=%q", err, pwHash, salt)

	if err != nil {

		return map[string]interface{}{"success": false, "message": "用户名或密码错误: 用户不存在"}

	}

	if !verifyPassword(password, salt, pwHash) {

		log.Printf("[LOGIN] password mismatch: input=%q hash=%q", password, pwHash)

		return map[string]interface{}{"success": false, "message": "用户名或密码错误: 密码不匹配"}

	}

	token, err := jwtEncode(map[string]interface{}{

		"username": username,

		"role": role,
	})

	if err != nil {

		return map[string]interface{}{"success": false, "message": "Token 生成失败"}

	}

	return map[string]interface{}{

		"success": true,

		"token": token,

		"username": username,

		"role": role,
	}

}

func apiRegister(username, password string) map[string]interface{} {

	var count int

	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)

	if count > 0 {

		return map[string]interface{}{"success": false, "message": "系统已初始化，不允许注册新用户"}

	}

	salt := generateSalt()

	pwHash := hashPassword(password, salt)

	_, err := db.Exec(

		"INSERT INTO users (username, password_hash, salt) VALUES (?, ?, ?)",

		username, pwHash, salt)

	if err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("注册失败: %v", err)}

	}

	return map[string]interface{}{"success": true, "message": "注册成功，请登录"}

}

func apiChangePassword(username, oldPassword, newPassword string) map[string]interface{} {

	var pwHash, salt string

	err := db.QueryRow(

		"SELECT password_hash, salt FROM users WHERE username = ?", username,
	).Scan(&pwHash, &salt)

	if err != nil {

		return map[string]interface{}{"success": false, "message": "用户不存在"}

	}

	if !verifyPassword(oldPassword, salt, pwHash) {

		return map[string]interface{}{"success": false, "message": "旧密码错误"}

	}

	newSalt := generateSalt()

	newHash := hashPassword(newPassword, newSalt)

	_, err = db.Exec(

		"UPDATE users SET password_hash = ?, salt = ?, updated_at = datetime('now') WHERE username = ?",

		newHash, newSalt, username)

	if err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("修改失败: %v", err)}

	}

	return map[string]interface{}{"success": true, "message": "密码修改成功"}

}

func apiGetSettings() map[string]interface{} {

	rows, err := db.Query("SELECT key, value FROM settings")

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	defer rows.Close()

	settings := make(map[string]string)

	for rows.Next() {

		var key, value string

		rows.Scan(&key, &value)

		settings[key] = value

	}

	return map[string]interface{}{"success": true, "settings": settings}

}

func apiSaveSettings(settings map[string]string) map[string]interface{} {

	tx, err := db.Begin()

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	for key, value := range settings {

		_, err = tx.Exec(

			"INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES (?, ?, datetime('now'))",

			key, value)

		if err != nil {

			tx.Rollback()

			return map[string]interface{}{"success": false, "message": err.Error()}

		}

	}

	tx.Commit()

	return map[string]interface{}{"success": true, "message": "设置已保存"}

}

// ============ Mosquitto 控制 ============

func runCmd(name string, args ...string) (string, error) {

	// 打包产物为自包含目录，mosquitto_passwd 等工具与二进制同目录，
	// 不在 $PATH 中；优先从可执行文件同目录解析，找不到再回退系统 PATH。
	if !filepath.IsAbs(name) {
		if _, err := exec.LookPath(name); err != nil {
			if exe, e := os.Executable(); e == nil {
				candidate := filepath.Join(filepath.Dir(exe), name)
				if _, se := os.Stat(candidate); se == nil {
					name = candidate
				}
			}
		}
	}

	cmd := exec.Command(name, args...)

	out, err := cmd.Output()

	if err != nil {

		if ee, ok := err.(*exec.ExitError); ok {

			return string(ee.Stderr), err

		}

		return "", err

	}

	return string(out), nil

}

// isMosquittoAlive 通过 TCP 探测判断 mosquitto 是否真正在监听，避免僵尸进程误判。
// tar.gz 一键部署模式无 systemd，不能用 systemctl 判断。
func isMosquittoAlive() bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:1883", 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func getMosquittoStatus() map[string]interface{} {

	if isMosquittoAlive() {

		uptime := getUptime()

		return map[string]interface{}{"running": true, "status": "running", "uptime": uptime}

	}

	return map[string]interface{}{"running": false, "status": "stopped"}

}

func getUptime() string {

	if mosquittoStartTime.IsZero() {
		return "unknown"
	}
	d := time.Since(mosquittoStartTime)
	if d < 0 {
		return "unknown"
	}
	// 输出人类可读的运行时长，例如 "2h3m4s"
	return d.Truncate(time.Second).String()

}

func reloadMosquitto() map[string]interface{} {

	if isMosquittoAlive() {

		mosquittoCmd.Process.Signal(syscall.SIGHUP)

		return map[string]interface{}{"success": true, "message": "配置已重载"}

	}

	return map[string]interface{}{"success": false, "message": "Mosquitto 未在运行"}

}

func restartMosquitto() map[string]interface{} {

	if mosquittoCmd != nil && mosquittoCmd.Process != nil {

		if mosquittoCmd.ProcessState == nil || !mosquittoCmd.ProcessState.Exited() {
			mosquittoCmd.Process.Kill()
		}
		mosquittoCmd.Wait()

	}

	bootstrapMosquitto()

	if mosquittoCmd != nil && mosquittoCmd.Process != nil {

		return map[string]interface{}{"success": true, "message": fmt.Sprintf("Mosquitto 已重启 (PID: %d)", mosquittoCmd.Process.Pid)}

	}

	return map[string]interface{}{"success": false, "message": "重启失败"}

}

func startMosquitto() map[string]interface{} {

	if isMosquittoAlive() {

		return map[string]interface{}{"success": false, "message": "Mosquitto 已在运行中"}

	}

	// 旧进程若已退出成僵尸，先回收再重启，避免句柄占用与端口冲突。
	if mosquittoCmd != nil && mosquittoCmd.Process != nil {
		mosquittoCmd.Wait()
		mosquittoCmd = nil
	}

	// Re-bootstrap
	bootstrapMosquitto()

	if mosquittoCmd != nil && mosquittoCmd.Process != nil {

		return map[string]interface{}{"success": true, "message": fmt.Sprintf("Mosquitto 已启动 (PID: %d)", mosquittoCmd.Process.Pid)}

	}

	return map[string]interface{}{"success": false, "message": "启动失败"}

}

func stopMosquitto() map[string]interface{} {

	if mosquittoCmd != nil && mosquittoCmd.Process != nil {

		// 进程可能已自行退出成为僵尸，Kill 会返回 os: process already finished，忽略即可。
		if mosquittoCmd.ProcessState == nil || !mosquittoCmd.ProcessState.Exited() {
			mosquittoCmd.Process.Kill()
		}
		mosquittoCmd.Wait()

		mosquittoCmd = nil
		mosquittoStartTime = time.Time{}

		return map[string]interface{}{"success": true, "message": "Mosquitto 已停止"}

	}

	return map[string]interface{}{"success": false, "message": "Mosquitto 未在运行"}

}

func getLogs() map[string]interface{} {

	logFile := filepath.Join(mosqRunDir, "log", "mosquitto.log")
	if mosqRunDir == "" {
		logFile = "/var/log/mosquitto/mosquitto.log"
	}

	data, err := os.ReadFile(logFile)

	if err != nil {

		// fallback: try journalctl

		out, err2 := runCmd("journalctl", "-u", "mosquitto", "--no-pager", "-n", "100")

		if err2 != nil {

			return map[string]interface{}{"success": false, "message": "无法读取日志: " + err2.Error()}

		}

		lines := strings.Split(strings.TrimSpace(out), "\n")

		if len(lines) > 100 {

			lines = lines[len(lines)-100:]

		}

		return map[string]interface{}{"success": true, "logs": lines}

	}

	lines := strings.Split(string(data), "\n")

	if len(lines) > 100 {

		lines = lines[len(lines)-100:]

	}

	return map[string]interface{}{"success": true, "logs": lines}

}

func getAlerts() map[string]interface{} {

	rows, err := db.Query("SELECT key, value FROM settings WHERE key LIKE 'alert_%'")

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	defer rows.Close()

	alerts := make(map[string]string)

	for rows.Next() {

		var k, v string

		rows.Scan(&k, &v)

		alerts[k] = v

	}

	return map[string]interface{}{"success": true, "alerts": alerts}

}

func saveAlerts(alerts map[string]string) map[string]interface{} {

	tx, err := db.Begin()

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	for k, v := range alerts {

		_, err = tx.Exec(

			"INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES (?, ?, datetime('now'))",

			k, v)

		if err != nil {

			tx.Rollback()

			return map[string]interface{}{"success": false, "message": err.Error()}

		}

	}

	tx.Commit()

	return map[string]interface{}{"success": true, "message": "告警配置已保存"}

}

// mqttAuthEnabled 从 settings 表读取 MQTT 客户端认证开关，默认 false（开箱即用，允许匿名）。
func mqttAuthEnabled() bool {
	// bootstrapMosquitto() 在 initDB() 之前调用，此时 db 尚未初始化；
	// 首次启动读不到开关时返回 false（默认允许匿名），符合开箱即用设计。
	if db == nil {
		return false
	}
	var value string
	err := db.QueryRow("SELECT value FROM settings WHERE key = 'mqtt_auth_enabled'").Scan(&value)
	if err != nil {
		return false
	}
	return value == "true" || value == "1"
}

// getMqttAuthStatus 返回当前 MQTT 认证状态与实际生效的匿名连接开关。
func getMqttAuthStatus() map[string]interface{} {
	enabled := mqttAuthEnabled()
	confFile := filepath.Join(mosqRunDir, "mosquitto.conf")
	anonymous := true
	if data, err := os.ReadFile(confFile); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "allow_anonymous false") {
				anonymous = false
				break
			}
		}
	}
	return map[string]interface{}{
		"success":   true,
		"enabled":   enabled,
		"anonymous": anonymous,
	}
}

// setMqttAuth 开启/关闭 MQTT 客户端认证：改写 mosquitto.conf 的 allow_anonymous 与 password_file，
// 持久化开关到 settings，并重载 broker 使其生效。关闭时保持匿名连接、移除 password_file。
// 官方插件式认证块标记，便于在生成的 conf 中原位改写
const authBlockBegin = "# webui-managed-auth-begin"
const authBlockEnd = "# webui-managed-auth-end"

// authPluginBlock 生成认证配置块（mosquitto 2.1 起 password_file/acl_file 选项
// 已废弃、3.0 将移除，改用官方 mosquitto_password_file / mosquitto_acl_file 插件）。
// 块置于首个 listener 之前，对全部监听器生效，与旧全局 password_file 行为一致。
func authPluginBlock(enabled bool) string {
	if !enabled || WebuiPluginDir == "" {
		return ""
	}
	pwPlugin := filepath.Join(WebuiPluginDir, "mosquitto_password_file.so")
	if _, err := os.Stat(pwPlugin); err != nil {
		log.Printf("警告: 未找到密码认证插件 %s，MQTT 认证无法启用", pwPlugin)
		return ""
	}
	lines := []string{
		authBlockBegin,
		"plugin " + pwPlugin,
		"plugin_opt_password_file " + PasswdFile,
	}
	aclPlugin := filepath.Join(WebuiPluginDir, "mosquitto_acl_file.so")
	if aclHasRules() {
		if _, err := os.Stat(aclPlugin); err == nil {
			lines = append(lines, "plugin "+aclPlugin, "plugin_opt_acl_file "+ACLFile)
		} else {
			log.Printf("警告: 未找到 ACL 插件 %s，ACL 规则未生效", aclPlugin)
		}
	}
	lines = append(lines, authBlockEnd)
	return strings.Join(lines, "\n") + "\n"
}

// rebuildConfAuth 重写 conf 中的认证段：剥离标记块、历史废弃选项与本插件行，
// 在首个 listener 之前重建认证块，并为每个 listener 补 allow_anonymous。
func rebuildConfAuth(confFile string, enabled bool) error {
	data, err := os.ReadFile(confFile)
	if err != nil {
		return err
	}
	base := make([]string, 0, len(strings.Split(string(data), "\n")))
	inBlock := false
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if t == authBlockBegin {
			inBlock = true
			continue
		}
		if t == authBlockEnd {
			inBlock = false
			continue
		}
		if inBlock {
			continue
		}
		// 剥离历史写法与新插件行（conf 由 WebUI 全托管，插件行均为本程序生成）
		if strings.HasPrefix(t, "allow_anonymous ") ||
			strings.HasPrefix(t, "password_file ") ||
			strings.HasPrefix(t, "acl_file ") ||
			strings.HasPrefix(t, "plugin ") ||
			strings.HasPrefix(t, "plugin_opt_") {
			continue
		}
		base = append(base, line)
	}

	anonValue := "true"
	if enabled {
		anonValue = "false"
	}
	out := make([]string, 0, len(base)+8)
	authInserted := false
	for _, line := range base {
		t := strings.TrimSpace(line)
		if !authInserted && strings.HasPrefix(t, "listener ") {
			out = append(out, strings.TrimRight(authPluginBlock(enabled), "\n"))
			authInserted = true
		}
		out = append(out, line)
		if strings.HasPrefix(t, "listener ") {
			out = append(out, "allow_anonymous "+anonValue)
		}
	}
	if !authInserted {
		out = append(out, strings.TrimRight(authPluginBlock(enabled), "\n"))
	}

	newConf := strings.Join(out, "\n")
	newConf = strings.ReplaceAll(newConf, "\n\n\n", "\n\n")
	if !strings.HasSuffix(newConf, "\n") {
		newConf += "\n"
	}
	return os.WriteFile(confFile, []byte(newConf), 0644)
}

// 内部 MQTT 账号：后端订阅器/探针客户端在开启认证后需以该账号连接 broker
const internalMQTTUser = "mosquitto-webui-backend"

// internalMQTTPass 读取或生成内部 MQTT 账号密码（明文仅存于本机数据库 settings 表）
func internalMQTTPass() string {
	var v string
	if err := db.QueryRow("SELECT value FROM settings WHERE key='internal_mqtt_pass'").Scan(&v); err == nil && v != "" {
		return v
	}
	b := make([]byte, 24)
	rand.Read(b)
	pass := hex.EncodeToString(b)
	db.Exec("INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES ('internal_mqtt_pass', ?, datetime('now'))", pass)
	return pass
}

// ensureInternalMQTTUser 开启认证时在密码文件中确保内部账号存在，关闭时移除。
// 密码文件修改需配合 SIGHUP/reload 才对 broker 生效。
func ensureInternalMQTTUser(enabled bool) {
	if PasswdFile == "" {
		return
	}
	if enabled {
		runCmd("mosquitto_passwd", "-b", PasswdFile, internalMQTTUser, internalMQTTPass())
	} else {
		runCmd("mosquitto_passwd", "-D", PasswdFile, internalMQTTUser)
	}
}

// applyMQTTSubCredentials 开启 MQTT 认证时为后端客户端附加内部账号凭证
func applyMQTTSubCredentials(opts *paho.ClientOptions) {
	if mqttAuthEnabled() {
		opts.SetUsername(internalMQTTUser)
		opts.SetPassword(internalMQTTPass())
	}
}

func setMqttAuth(enabled bool) map[string]interface{} {
	confFile := filepath.Join(mosqRunDir, "mosquitto.conf")
	// 开启认证前确保密码文件存在且对 mosquitto(nobody) 可读，否则插件加载会失败
	if enabled {
		if _, err := os.Stat(PasswdFile); os.IsNotExist(err) {
			os.WriteFile(PasswdFile, []byte(""), 0644)
		}
		os.Chmod(PasswdFile, 0644)
		// 确保后端内部账号存在（订阅器/探针客户端需要凭证才能连上 broker）
		ensureInternalMQTTUser(true)
	}
	if err := rebuildConfAuth(confFile, enabled); err != nil {
		return map[string]interface{}{"success": false, "message": "保存配置失败: " + err.Error()}
	}

	value := "false"
	if enabled {
		value = "true"
	}
	if _, err := db.Exec("INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES ('mqtt_auth_enabled', ?, datetime('now'))", value); err != nil {
		return map[string]interface{}{"success": false, "message": "保存开关失败: " + err.Error()}
	}

	// 关闭认证时移除内部账号，保持密码文件干净
	if !enabled {
		ensureInternalMQTTUser(false)
	}

	// 认证状态变化后，订阅器凭证随之变化：断开重建，立即以正确凭证重连
	if mqttClient != nil {
		mqttClient.Disconnect(250)
		mqttClient = nil
	}
	startMQTTSubscriber()

	msg := "MQTT 认证已关闭，允许匿名连接"
	if enabled {
		msg = "MQTT 认证已开启，客户端需使用设备账号连接"
	}
	// password-file/acl-file 插件在 SIGHUP 时不重读密码/ACL 文件，
	// 必须重启 broker 才能让认证与 ACL 生效；重启失败则尝试拉起。
	restarted := restartMosquitto()
	applyMsg := fmt.Sprintf("%v", restarted["message"])
	if restarted["success"] != true {
		started := startMosquitto()
		applyMsg = fmt.Sprintf("%v", started["message"])
	}
	return map[string]interface{}{
		"success": true,
		"message": msg + "；" + applyMsg,
		"enabled": enabled,
	}
}

func getConfig() map[string]interface{} {

	confFile := filepath.Join(mosqRunDir, "mosquitto.conf")
	data, err := os.ReadFile(confFile)
	if err != nil {
		if MosqConf != "" {
			data, err = os.ReadFile(MosqConf)
		}
		if err != nil {
			return map[string]interface{}{"success": false, "message": err.Error()}
		}
	}
	return map[string]interface{}{"success": true, "config": string(data)}

}

func saveConfig(newConfig string) map[string]interface{} {

	confFile := filepath.Join(mosqRunDir, "mosquitto.conf")
	if mosqRunDir == "" {
		confFile = MosqConf
	}
	// 覆盖前保存快照，供配置历史页回滚
	snapshotConfig(confFile)
	// mosquitto 2.x drop 到 nobody 后需读 conf，0644 保证可读（原 0600 会导致重载失败）
	err := os.WriteFile(confFile, []byte(newConfig), 0644)
	if err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	return map[string]interface{}{"success": true, "message": "配置已保存，请重载生效"}

}

func getListeners() map[string]interface{} {

	confFile := filepath.Join(mosqRunDir, "mosquitto.conf")
	data, err := os.ReadFile(confFile)
	if err != nil && MosqConf != "" {
		data, err = os.ReadFile(MosqConf)
	}
	if err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}
	listeners := []map[string]interface{}{}

	for _, line := range strings.Split(string(data), "\n") {

		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "listener") {

			parts := strings.Fields(line)

			if len(parts) >= 2 {

				protocol := "tcp"

				if len(parts) > 2 {

					protocol = parts[2]

				}

				listeners = append(listeners, map[string]interface{}{

					"port": parts[1],

					"protocol": protocol,

					"raw": line,
				})

			}

		}

	}

	return map[string]interface{}{"success": true, "listeners": listeners}

}

func getStats() map[string]interface{} {

	running := isMosquittoAlive()
	if !running {
		return map[string]interface{}{"success": true, "output": "Mosquitto 未在运行"}
	}

	out := fmt.Sprintf("Mosquitto 运行中 | 启动时长: %s", getUptime())
	if mosquittoCmd != nil && mosquittoCmd.Process != nil {
		out = fmt.Sprintf("Mosquitto 运行中 (PID: %d) | 启动时长: %s", mosquittoCmd.Process.Pid, getUptime())
	}

	return map[string]interface{}{"success": true, "output": out}

}

// ============ 用户管理 ============

func getUsers() map[string]interface{} {

	// mosquitto 2.1+ 已移除 mosquitto_passwd -l 选项，直接解析密码文件每行 "用户名:哈希"。
	data, err := os.ReadFile(PasswdFile)
	if err != nil && !os.IsNotExist(err) {
		return map[string]interface{}{"success": false, "message": err.Error()}
	}

	users := []map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name := strings.SplitN(line, ":", 2)[0]
		if name != "" {
			users = append(users, map[string]string{"username": name})
		}
	}

	return map[string]interface{}{"success": true, "users": users}

}

func addUser(username, password string) map[string]interface{} {

	_, err := runCmd("mosquitto_passwd", "-b", PasswdFile, username, password)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	os.Chmod(PasswdFile, 0644) // mosquitto drop 到 nobody 后需可读

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("用户 %s 已添加", username)}

}

func deleteUser(username string) map[string]interface{} {

	_, err := runCmd("mosquitto_passwd", "-D", PasswdFile, username)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	os.Chmod(PasswdFile, 0644) // mosquitto drop 到 nobody 后需可读

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("用户 %s 已删除", username)}

}

func changePassword(username, password string) map[string]interface{} {

	_, err := runCmd("mosquitto_passwd", "-b", PasswdFile, username, password)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	os.Chmod(PasswdFile, 0644) // mosquitto drop 到 nobody 后需可读

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("用户 %s 密码已修改", username)}

}

// ============ 连接监控 ============

func brokerListenPorts() map[int]bool {

	ports := map[int]bool{}

	if f, err := os.Open(MosqConf); err == nil {

		defer f.Close()

		sc := bufio.NewScanner(f)

		for sc.Scan() {

			line := strings.TrimSpace(sc.Text())

			if strings.HasPrefix(line, "#") {

				continue

			}

			fields := strings.Fields(line)

			if len(fields) >= 2 && (fields[0] == "listener" || fields[0] == "port") {

				if p, err := strconv.Atoi(fields[1]); err == nil {

					ports[p] = true

				}

			}

		}

	}

	if len(ports) == 0 {

		ports[1883] = true

		ports[8883] = true

		ports[8080] = true

	}

	return ports

}

func splitIPPort(addr string) (string, string) {

	if strings.HasPrefix(addr, "[") {

		rest := addr[1:]

		if idx := strings.Index(rest, "]"); idx >= 0 {

			return rest[:idx], strings.TrimPrefix(rest[idx+1:], ":")

		}

	}

	if idx := strings.LastIndex(addr, ":"); idx >= 0 {

		return addr[:idx], addr[idx+1:]

	}

	return addr, ""

}

func getConnections() map[string]interface{} {

	// 仅统计连入 broker 监听端口的 established 连接，显示真实对端地址

	ports := brokerListenPorts()

	out, err := runCmd("ss", "-tn", "state", "established")

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	clients := []map[string]string{}

	uniq := map[string]bool{}

	portList := make([]int, 0, len(ports))

	for p := range ports {

		portList = append(portList, p)

	}

	sort.Ints(portList)

	strPorts := make([]string, 0, len(portList))

	for _, p := range portList {

		strPorts = append(strPorts, strconv.Itoa(p))

	}

	lines := strings.Split(strings.TrimSpace(out), "\n")

	for i := 1; i < len(lines); i++ {

		parts := strings.Fields(lines[i])

		// 兼容 5 列（State Recv-Q Send-Q Local Peer）与 4 列（无 State）两种输出

		var local, peer string

		if len(parts) >= 5 {

			local, peer = parts[3], parts[4]

		} else if len(parts) == 4 {

			local, peer = parts[2], parts[3]

		} else {

			continue

		}

		_, lp := splitIPPort(local)

		port, err := strconv.Atoi(lp)

		if err != nil || !ports[port] {

			continue

		}

		ph, pp := splitIPPort(peer)

		// IPv4-mapped IPv6 (::ffff:a.b.c.d) 显示为纯 IPv4

		if strings.HasPrefix(ph, "::ffff:") {

			m := ph[7:]

			if net.ParseIP(m) != nil && strings.Contains(m, ".") {

				ph = m

			}

		}

		clients = append(clients, map[string]string{

			"client_id": ph + ":" + pp,

			"ip": ph,

			"local_port": strconv.Itoa(port),

			"connected_at": "-",

			"username": "-",

		})

		uniq[ph] = true

	}

	bridgeCount := 0

	if entries, err := os.ReadDir(BridgeConfDir); err == nil {

		for _, e := range entries {

			if strings.HasSuffix(e.Name(), ".conf") {

				bridgeCount++

			}

		}

	}

	return map[string]interface{}{

		"success": true,

		"current": len(clients),

		"unique": len(uniq),

		"ports": strings.Join(strPorts, ","),

		"bridges": bridgeCount,

		"clients": clients,

	}

}

// disconnectClient 设备剔除：内核级断开连入 broker 的指定客户端连接（ss -K）

func disconnectClient(ip, port string) map[string]interface{} {

	ip = strings.TrimSpace(ip)

	port = strings.TrimSpace(port)

	if ip == "" {

		return map[string]interface{}{"success": false, "message": "参数不完整"}

	}

	p, err := strconv.Atoi(port)

	if err != nil {

		return map[string]interface{}{"success": false, "message": "参数不完整"}

	}

	// 仅允许断开 broker 监听端口上的连接，防止误杀任意 TCP

	if !brokerListenPorts()[p] {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("端口 %s 不是 broker 监听端口，拒绝操作", port)}

	}

	out, err := runCmd("ss", "-K", "dst = "+ip, "dport = :"+port)

	out = strings.TrimSpace(out)

	if err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("内核不支持连接剔除（需 CONFIG_INET_DIAG_DESTROY）：%s", out)}

	}

	if strings.Contains(out, "Destroyed") || strings.Contains(out, "匹配") {

		return map[string]interface{}{"success": true, "message": fmt.Sprintf("已断开 %s:%s", ip, port)}

	}

	return map[string]interface{}{"success": false, "message": fmt.Sprintf("未找到匹配连接（%s:%s 可能已断开）", ip, port)}

}

// ============ 桥接管理 ============

func getBridges() map[string]interface{} {

	bridges := []map[string]string{}

	entries, err := os.ReadDir(BridgeConfDir)

	if err == nil {

		for _, e := range entries {

			if strings.HasSuffix(e.Name(), ".conf") {

				bridges = append(bridges, map[string]string{

					"name": strings.TrimSuffix(e.Name(), ".conf"),

					"address": "-",

					"topic": "-",

					"local_topic": "-",

					"status": "unknown",
				})

			}

		}

	}

	return map[string]interface{}{"success": true, "bridges": bridges}

}

func addBridge(name, address, topic, localTopic, direction string) map[string]interface{} {

	if err := os.MkdirAll(BridgeConfDir, 0755); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	confPath := filepath.Join(BridgeConfDir, name+".conf")

	content := fmt.Sprintf("connection %s\naddress %s\n", name, address)

	// mosquitto 的 topic 指令第二参数是方向(in/out/out2/both)，不是本地主题。
	// 原实现把 local_topic 当方向传入会导致 "Invalid bridge topic direction" 使 broker 加载失败。
	if topic != "" {
		dir := direction
		if dir != "both" && dir != "in" && dir != "out" && dir != "out2" {
			dir = "out"
		}
		content += fmt.Sprintf("topic %s %s\n", topic, dir)
	}
	// localTopic 为前端保留字段，mosquitto 原生 topic 指令不支持本地主题重命名，忽略之。
	_ = localTopic

	// mosquitto drop 到 nobody 后需读取 include_dir 下的桥接配置，权限须 0644
	if err := os.WriteFile(confPath, []byte(content), 0644); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}
	reloadMosquitto() // 新增桥接后热重载，使 include_dir 配置生效

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("桥接 %s 已添加", name)}

}

func deleteBridge(name string) map[string]interface{} {

	confPath := filepath.Join(BridgeConfDir, name+".conf")

	if _, err := os.Stat(confPath); err == nil {

		os.Remove(confPath)

	}
	reloadMosquitto() // 删除桥接后热重载

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("桥接 %s 已删除", name)}

}

// ============ 动态安全 ============

func readSecurityDB() map[string]interface{} {

	if _, err := os.Stat(SecDB); err != nil {

		return map[string]interface{}{"roles": []interface{}{}, "users": []interface{}{}}

	}

	data, err := os.ReadFile(SecDB)

	if err != nil {

		return map[string]interface{}{"roles": []interface{}{}, "users": []interface{}{}}

	}

	var db map[string]interface{}

	if err := json.Unmarshal(data, &db); err != nil {

		return map[string]interface{}{"roles": []interface{}{}, "users": []interface{}{}}

	}

	if db["roles"] == nil {

		db["roles"] = []interface{}{}

	}

	if db["users"] == nil {

		db["users"] = []interface{}{}

	}

	return db

}

func writeSecurityDB(db map[string]interface{}) error {

	data, err := json.MarshalIndent(db, "", "  ")

	if err != nil {

		return err

	}

	return os.WriteFile(SecDB, data, 0600)

}

func getSecurityStatus() map[string]interface{} {

	db := readSecurityDB()

	roles, _ := db["roles"].([]interface{})

	users, _ := db["users"].([]interface{})

	aclRules := 0

	for _, r := range roles {

		if rm, ok := r.(map[string]interface{}); ok {

			if acl, ok := rm["acl"].([]interface{}); ok {

				aclRules += len(acl)

			}

		}

	}

	return map[string]interface{}{

		"success": true,

		"enabled": true,

		"roles": len(roles),

		"users": len(users),

		"acl_rules": aclRules,
	}

}

func getSecurityRoles() map[string]interface{} {

	db := readSecurityDB()

	roles, _ := db["roles"].([]interface{})

	result := []map[string]interface{}{}

	for _, r := range roles {

		if rm, ok := r.(map[string]interface{}); ok {

			result = append(result, map[string]interface{}{

				"name": rm["name"],

				"permissions": rm["permissions"],
			})

		}

	}

	return map[string]interface{}{"success": true, "roles": result}

}

func addSecurityRole(name string, permissions []interface{}) map[string]interface{} {

	db := readSecurityDB()

	roles, _ := db["roles"].([]interface{})

	roles = append(roles, map[string]interface{}{

		"name": name,

		"permissions": permissions,
	})

	db["roles"] = roles

	if err := writeSecurityDB(db); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("角色 %s 已添加", name)}

}

func deleteSecurityRole(name string) map[string]interface{} {

	db := readSecurityDB()

	roles, _ := db["roles"].([]interface{})

	filtered := []interface{}{}

	for _, r := range roles {

		if rm, ok := r.(map[string]interface{}); ok {

			if rm["name"] != name {

				filtered = append(filtered, r)

			}

		}

	}

	db["roles"] = filtered

	if err := writeSecurityDB(db); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("角色 %s 已删除", name)}

}

func addSecurityACL(user, topic, action string) map[string]interface{} {

	db := readSecurityDB()

	roles, _ := db["roles"].([]interface{})

	found := false

	for _, r := range roles {

		rm, ok := r.(map[string]interface{})

		if !ok {

			continue

		}

		if rm["name"] == user {

			acl, _ := rm["acl"].([]interface{})

			acl = append(acl, map[string]interface{}{

				"topic": topic,

				"action": action,
			})

			rm["acl"] = acl

			found = true

			break

		}

	}

	if !found {

		newRole := map[string]interface{}{

			"name": user,

			"acl": []interface{}{

				map[string]interface{}{"topic": topic, "action": action},
			},
		}

		roles = append(roles, newRole)

	}

	db["roles"] = roles

	if err := writeSecurityDB(db); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": "ACL 规则已添加"}

}

// ============ 备份恢复 ============

func getBackups() map[string]interface{} {

	if err := os.MkdirAll(BackupDir, 0755); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	backups := []map[string]interface{}{}

	entries, _ := os.ReadDir(BackupDir)

	for _, e := range entries {

		if strings.HasSuffix(e.Name(), ".tar.gz") {

			info, err := e.Info()

			if err != nil {

				continue // 跳过无法读取的文件信息

			}

			backups = append(backups, map[string]interface{}{

				"id": strings.TrimSuffix(e.Name(), ".tar.gz"),

				"time": info.ModTime().Format("2006-01-02 15:04:05"),

				"type": "full",

				"size": info.Size(),
			})

		}

	}

	return map[string]interface{}{"success": true, "backups": backups}

}

func exportBackup(typ string) map[string]interface{} {

	if err := os.MkdirAll(BackupDir, 0755); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	ts := time.Now().Format("20060102_150405")

	backupFile := filepath.Join(BackupDir, fmt.Sprintf("backup_%s.tar.gz", ts))

	var files []string

	if typ == "config" || typ == "all" {

		// 优先备份实际生效的 mosquitto.conf（自包含模式在 run/ 下），再来回退到系统路径
		activeConf := MosqConf
		if mosqRunDir != "" {
			if candidate := filepath.Join(mosqRunDir, "mosquitto.conf"); fileExists(candidate) {
				activeConf = candidate
			}
		}
		if activeConf != "" && fileExists(activeConf) {
			files = append(files, activeConf)
		}
		files = append(files, PasswdFile)

	}

	if typ == "data" || typ == "all" {

		// 数据目录相对化到 exe 同目录 data（原硬编码 /var/lib/mosquitto 在非 root 自包含部署下不存在）
		dataDir := filepath.Dir(DBPath)
		if dataDir != "" && dataDir != "." {
			files = append(files, dataDir)
		}

	}

	args := []string{"czf", backupFile}

	args = append(args, files...)

	cmd := exec.Command("tar", args...)

	if out, err := cmd.CombinedOutput(); err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("备份失败: %v: %s", err, string(out))}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("备份已创建: %s", backupFile)}

}

func restoreBackup() map[string]interface{} {

	// 列出可用备份，让用户选择恢复哪个

	backups := getBackups()

	if !backups["success"].(bool) {

		return backups

	}

	backupList, _ := backups["backups"].([]map[string]interface{})

	if len(backupList) == 0 {

		return map[string]interface{}{"success": false, "message": "没有可用的备份文件"}

	}

	// 恢复最新的备份

	latest := backupList[len(backupList)-1]

	backupID, ok := latest["id"].(string)

	if !ok {

		return map[string]interface{}{"success": false, "message": "备份 ID 格式错误"}

	}

	backupFile := filepath.Join(BackupDir, backupID+".tar.gz")

	cmd := exec.Command("tar", "xzf", backupFile, "-C", "/")

	if out, err := cmd.CombinedOutput(); err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("恢复失败: %v: %s", err, string(out))}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("已从 %s 恢复，请重载服务", backupFile)}

}

// ============ HTTP 处理器 ============

func writeJSON(w http.ResponseWriter, data interface{}, code int) {

	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	w.Header().Set("Access-Control-Allow-Origin", AllowedOrigin)

	w.Header().Set("X-Content-Type-Options", "nosniff")

	w.Header().Set("X-Frame-Options", "DENY")

	w.WriteHeader(code)

	json.NewEncoder(w).Encode(data)

}

func readBody(w http.ResponseWriter, r *http.Request) map[string]interface{} {

	// 限制 body 大小 1MB，防止恶意大请求撑爆内存

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	body, err := io.ReadAll(r.Body)

	if err != nil || len(body) == 0 {

		return make(map[string]interface{})

	}

	var data map[string]interface{}

	if err := json.Unmarshal(body, &data); err != nil {

		writeJSON(w, map[string]interface{}{"success": false, "message": "无效的 JSON"}, 400)

		return make(map[string]interface{})

	}

	return data

}

func handleSystemInfo(w http.ResponseWriter, r *http.Request) {

	info := map[string]interface{}{

		"hostname": getHostname(),

		"os_name": getOSName(),

		"os_version": getOSVersion(),

		"kernel": getKernelVersion(),

		"arch": getArch(),

		"python_version": "N/A (Go backend)",

		"mosquitto_version": getMosquittoVersion(),

		"uptime": getUptime(),
	}

	writeJSON(w, info, 200)

}

func getHostname() string {

	h, err := os.Hostname()

	if err != nil {

		return "unknown"

	}

	return h

}

func getOSName() string {

	data, err := os.ReadFile("/etc/os-release")

	if err != nil {

		return "unknown"

	}

	for _, line := range strings.Split(string(data), "\n") {

		if strings.HasPrefix(line, "NAME=") {

			return strings.Trim(strings.TrimPrefix(line, "NAME="), `"`)

		}

	}

	return "unknown"

}

func getOSVersion() string {

	data, err := os.ReadFile("/etc/os-release")

	if err != nil {

		return "unknown"

	}

	for _, line := range strings.Split(string(data), "\n") {

		if strings.HasPrefix(line, "VERSION=") {

			return strings.Trim(strings.TrimPrefix(line, "VERSION="), `"`)

		}

	}

	return "unknown"

}

func getKernelVersion() string {

	out, err := runCmd("uname", "-r")

	if err != nil {

		return "unknown"

	}

	return strings.TrimSpace(out)

}

func getArch() string {

	out, err := runCmd("uname", "-m")

	if err != nil {

		return "unknown"

	}

	return strings.TrimSpace(out)

}

func getMosquittoVersion() string {

	out, err := runCmd(MosqBin, "-h")

	if err != nil {

		return "unknown"

	}

	for _, line := range strings.Split(out, "\n") {

		if strings.Contains(line, "mosquitto version") {

			parts := strings.Fields(line)

			for i, p := range parts {

				if p == "version" && i+1 < len(parts) {

					return parts[i+1]

				}

			}

		}

	}

	return "unknown"

}

func handleAuthCheck(w http.ResponseWriter, r *http.Request) {

	writeJSON(w, map[string]interface{}{"success": true, "message": "认证系统正常"}, 200)

}

func handleLogin(w http.ResponseWriter, r *http.Request, data map[string]interface{}) {

	username, _ := data["username"].(string)

	password, _ := data["password"].(string)

	log.Printf("[LOGIN] attempt: user=%q", username)

	result := apiLogin(username, password)
	if ok, _ := result["success"].(bool); ok {
		logOperation(username, "登录", "WebUI 登录成功")
	}
	writeJSON(w, result, 200)

}

func handleRegister(w http.ResponseWriter, r *http.Request, data map[string]interface{}) {

	username, _ := data["username"].(string)

	password, _ := data["password"].(string)

	writeJSON(w, apiRegister(username, password), 200)

}

func handleChangePassword(w http.ResponseWriter, r *http.Request, data map[string]interface{}) {

	claims, ok := requireAuth(r)

	if !ok {

		writeJSON(w, map[string]interface{}{"success": false, "message": "未登录"}, 401)

		return

	}

	oldPw, _ := data["old_password"].(string)

	newPw, _ := data["new_password"].(string)

	username, _ := claims["username"].(string)

	writeJSON(w, apiChangePassword(username, oldPw, newPw), 200)

}

// GET 路由

func handleGet(w http.ResponseWriter, r *http.Request) {

	path := r.URL.Path

	// 公开路由

	if path == "/api/auth/check" {

		handleAuthCheck(w, r)

		return

	}

	// 需要认证

	claims, ok := requireAuth(r)

	if !ok {

		writeJSON(w, map[string]interface{}{"success": false, "message": "未登录"}, 401)

		return

	}

	_ = claims

	switch path {

	case "/api/status":

		writeJSON(w, getMosquittoStatus(), 200)

	case "/api/config":

		writeJSON(w, getConfig(), 200)

	case "/api/listeners":

		writeJSON(w, getListeners(), 200)

	case "/api/stats":

		writeJSON(w, getStats(), 200)

	case "/api/users":

		writeJSON(w, getUsers(), 200)

	case "/api/mqtt-auth":

		writeJSON(w, getMqttAuthStatus(), 200)

	case "/api/connections":

		writeJSON(w, getConnections(), 200)

	case "/api/bridges":

		writeJSON(w, getBridges(), 200)

	case "/api/security":

		writeJSON(w, getSecurityStatus(), 200)

	case "/api/security/roles":

		writeJSON(w, getSecurityRoles(), 200)

	case "/api/backups":

		writeJSON(w, getBackups(), 200)

	case "/api/settings":

		writeJSON(w, apiGetSettings(), 200)

	case "/api/system":

		handleSystemInfo(w, r)

	case "/api/logs":

		writeJSON(w, getLogs(), 200)

	case "/api/alerts":

		writeJSON(w, getAlerts(), 200)

	case "/api/mqtt/messages":

		msgs := getMQTTMessages()
		if filter := r.URL.Query().Get("topic"); filter != "" {
			filtered := make([]mqttMessage, 0)
			for _, m := range msgs {
				if topicMatch(filter, m.Topic) {
					filtered = append(filtered, m)
				}
			}
			msgs = filtered
		}
		writeJSON(w, map[string]interface{}{"success": true, "messages": msgs}, 200)

	default:

		if handleExtraGet(w, r, path) {
			return
		}
		writeJSON(w, map[string]interface{}{"error": "Not found"}, 404)

	}

}

// POST 路由

func handlePost(w http.ResponseWriter, r *http.Request) {

	path := r.URL.Path

	data := readBody(w, r)

	// 公开路由

	switch path {

	case "/api/auth/login":

		handleLogin(w, r, data)

		return

	case "/api/auth/register":

		handleRegister(w, r, data)

		return

	case "/api/auth/change-password":

		handleChangePassword(w, r, data)

		return

	}

	// 需要认证

	claims, ok := requireAuth(r)

	if !ok {

		writeJSON(w, map[string]interface{}{"success": false, "message": "未登录"}, 401)

		return

	}

	// 统一记录写操作到 operation_logs（跳过密码类字段由 summarizePost 处理）
	opUser, _ := claims["username"].(string)
	logOperation(opUser, path, summarizePost(data))

	switch path {

	case "/api/restart":

		writeJSON(w, restartMosquitto(), 200)

	case "/api/reload":

		writeJSON(w, reloadMosquitto(), 200)

	case "/api/start":

		writeJSON(w, startMosquitto(), 200)

	case "/api/stop":

		writeJSON(w, stopMosquitto(), 200)

	case "/api/alerts":

		alertsConfig := make(map[string]string)

		if a, ok := data["alerts"].(map[string]interface{}); ok {

			for k, v := range a {

				alertsConfig[k] = fmt.Sprintf("%v", v)

			}

		}

		writeJSON(w, saveAlerts(alertsConfig), 200)

	case "/api/config":

		cfg, _ := data["config"].(string)

		writeJSON(w, saveConfig(cfg), 200)

	case "/api/users":

		username, _ := data["username"].(string)

		password, _ := data["password"].(string)

		writeJSON(w, addUser(username, password), 200)

	case "/api/users/password":

		username, _ := data["username"].(string)

		password, _ := data["password"].(string)

		writeJSON(w, changePassword(username, password), 200)

	case "/api/connections/disconnect":

		ip, _ := data["ip"].(string)

		port, _ := data["port"].(string)

		writeJSON(w, disconnectClient(ip, port), 200)

	case "/api/mqtt-auth":

		enabled, _ := data["enabled"].(bool)

		writeJSON(w, setMqttAuth(enabled), 200)

	case "/api/mqtt/publish":

		topic, _ := data["topic"].(string)
		payload, _ := data["payload"].(string)
		qos := int(data["qos"].(float64))
		retain, _ := data["retain"].(bool)
		writeJSON(w, publishMQTTMessage(topic, payload, byte(qos), retain), 200)

	case "/api/bridges":

		name, _ := data["name"].(string)

		address, _ := data["address"].(string)

		topic, _ := data["topic"].(string)

		localTopic, _ := data["local_topic"].(string)

		direction, _ := data["direction"].(string)

		writeJSON(w, addBridge(name, address, topic, localTopic, direction), 200)

	case "/api/security/roles":

		name, _ := data["name"].(string)

		permissions, _ := data["permissions"].([]interface{})

		writeJSON(w, addSecurityRole(name, permissions), 200)

	case "/api/security/acl":

		user, _ := data["user"].(string)

		topic, _ := data["topic"].(string)

		action, _ := data["action"].(string)

		writeJSON(w, addSecurityACL(user, topic, action), 200)

	case "/api/backup/config":

		writeJSON(w, exportBackup("config"), 200)

	case "/api/backup/data":

		writeJSON(w, exportBackup("data"), 200)

	case "/api/backup/all":

		writeJSON(w, exportBackup("all"), 200)

	case "/api/backup/config/restore":

		writeJSON(w, restoreBackup(), 200)

	case "/api/backup/data/restore":

		writeJSON(w, restoreBackup(), 200)

	case "/api/backup/all/restore":

		writeJSON(w, restoreBackup(), 200)

	case "/api/settings":

		settings := make(map[string]string)

		if s, ok := data["settings"].(map[string]interface{}); ok {

			for k, v := range s {

				settings[k] = fmt.Sprintf("%v", v)

			}

		}

		writeJSON(w, apiSaveSettings(settings), 200)

	default:

		if handleExtraPost(w, r, path, data) {
			return
		}
		writeJSON(w, map[string]interface{}{"error": "Not found"}, 404)

	}

}

// DELETE 路由

func handleDelete(w http.ResponseWriter, r *http.Request) {

	path := r.URL.Path

	_, ok := requireAuth(r)

	if !ok {

		writeJSON(w, map[string]interface{}{"success": false, "message": "未登录"}, 401)

		return

	}

	parts := strings.Split(path, "/")

	if len(parts) >= 3 {

		switch parts[1] {

		case "api":

			if len(parts) >= 4 {

				switch parts[2] {

				case "users":

					writeJSON(w, deleteUser(parts[3]), 200)

					return

				case "bridges":

					writeJSON(w, deleteBridge(parts[3]), 200)

					return

				case "security":

					if parts[3] == "roles" && len(parts) >= 5 {

						writeJSON(w, deleteSecurityRole(parts[4]), 200)

						return

					}

				}

			}

		}

	}

	writeJSON(w, map[string]interface{}{"error": "Not found"}, 404)

}

// OPTIONS 路由 (CORS)

func handleOptions(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Access-Control-Allow-Origin", AllowedOrigin)

	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")

	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	w.WriteHeader(204)

}

// 静态文件服务

func serveStatic(w http.ResponseWriter, r *http.Request) {

	// 防止路径穿越：用 filepath.Rel 检查最终路径是否在 WebuiDir 内

	cleanPath := filepath.Clean(r.URL.Path)

	filePath := filepath.Join(WebuiDir, cleanPath)

	relPath, err := filepath.Rel(WebuiDir, filePath)

	if err != nil || strings.HasPrefix(relPath, "..") || filepath.IsAbs(relPath) {

		http.NotFound(w, r)

		return

	}

	if _, err := os.Stat(filePath); err != nil {

		// SPA fallback: 返回 index.html

		filePath = filepath.Join(WebuiDir, "index.html")

	}

	http.ServeFile(w, r, filePath)

}

// ============ MQTT 订阅 (后台) ============

var mqttClient paho.Client

// 消息缓存（最近 200 条）

var mqttMessages []mqttMessage

var mqttMu sync.Mutex

type mqttMessage struct {
	Topic string `json:"topic"`

	Payload string `json:"payload"`

	QoS int `json:"qos"`

	Time string `json:"time"`
}

func startMQTTSubscriber() {

	opts := paho.NewClientOptions()

	opts.AddBroker("tcp://localhost:1883")

	opts.SetClientID("mosquitto-webui-backend")

	// 认证开启时以内部账号连接，避免 broker 开启认证后订阅器被拒
	applyMQTTSubCredentials(opts)

	opts.SetAutoReconnect(true)

	opts.SetConnectRetry(true)

	// 默认重试间隔 30s：首次连接时 broker 常尚未 listen，会拖到半分钟后才订阅。
	// 缩短到 1s，让主题树/消息缓存尽快可用。
	opts.SetConnectRetryInterval(1 * time.Second)

	opts.OnConnect = func(c paho.Client) {

		log.Println("[MQTT] 已连接到 Mosquitto Broker")

		// 订阅全部主题，供主题树浏览聚合真实活跃主题；保留消息列表由查询时临时订阅重放采集
		if token := c.Subscribe("#", 0, mqttMessageHandler); token.Wait() && token.Error() != nil {

			log.Printf("[MQTT] 订阅失败: %v", token.Error())

		}

	}

	opts.OnConnectionLost = func(c paho.Client, err error) {

		log.Printf("[MQTT] 连接断开: %v", err)

	}

	mqttClient = paho.NewClient(opts)

	if token := mqttClient.Connect(); token.Wait() && token.Error() != nil {

		log.Printf("[MQTT] 连接失败: %v", token.Error())

	}

}

func mqttMessageHandler(client paho.Client, msg paho.Message) {

	mqttMu.Lock()

	defer mqttMu.Unlock()

	m := mqttMessage{

		Topic: msg.Topic(),

		Payload: string(msg.Payload()),

		QoS: int(msg.Qos()),

		Time: time.Now().Format("2006-01-02 15:04:05"),
	}

	mqttMessages = append(mqttMessages, m)

	if len(mqttMessages) > 200 {

		mqttMessages = mqttMessages[len(mqttMessages)-200:]

	}

	log.Printf("[MQTT] 收到消息: topic=%s qos=%d len=%d", msg.Topic(), msg.Qos(), len(msg.Payload()))

}

func getMQTTMessages() []mqttMessage {

	mqttMu.Lock()

	defer mqttMu.Unlock()

	result := make([]mqttMessage, len(mqttMessages))

	copy(result, mqttMessages)

	return result

}

// ============ 主函数 ============

// ============ 启动 Mosquitto Broker ============
var mosquittoCmd *exec.Cmd

// mosquittoStartTime 记录最近一次成功启动 mosquitto 的时刻，用于 uptime；零值表示未启动。
var mosquittoStartTime time.Time

func bootstrapMosquitto() {
	// 获取可执行文件所在目录
	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("无法获取可执行文件路径: %v", err)
	}
	baseDir := filepath.Dir(exe)

	// 查找 mosquitto 二进制
	mosqBin := filepath.Join(baseDir, "mosquitto")
	if _, err := os.Stat(mosqBin); os.IsNotExist(err) {
		// 尝试系统路径
		mosqBin = "/usr/local/sbin/mosquitto"
		if _, err := os.Stat(mosqBin); os.IsNotExist(err) {
			log.Fatal("未找到 mosquitto 二进制，请将其放在 mosquitto-webui 同目录下")
		}
	}

	// 创建运行时目录
	runDir := filepath.Join(baseDir, "run")
	mosqRunDir = runDir
	os.MkdirAll(filepath.Join(runDir, "certs"), 0755)
	// mosquitto 2.x 启动后会 drop 到 nobody/mosquitto 用户写 pid、持久化库和日志，
	// 故 data/log 目录需对 drop 后的用户可写，否则子进程会因权限错误退出。
	os.MkdirAll(filepath.Join(runDir, "data"), 0777)
	os.MkdirAll(filepath.Join(runDir, "log"), 0777)
	os.Chmod(filepath.Join(runDir, "data"), 0777)
	os.Chmod(filepath.Join(runDir, "log"), 0777)

	// 生成 TLS 证书（首次运行）
	certFile := filepath.Join(runDir, "certs", "server.crt")
	keyFile := filepath.Join(runDir, "certs", "server.key")
	if _, err := os.Stat(certFile); os.IsNotExist(err) {
		log.Println("生成自签名 TLS 证书...")
		if err := generateSelfSignedCert(certFile, keyFile); err != nil {
			log.Fatalf("证书生成失败: %v", err)
		}
	}

	// 写 mosquitto.conf（遵循 MQTT 认证开关：默认匿名，开启后要求设备账号）
	// 认证使用官方插件方式（2.1 起 password_file/acl_file 选项已废弃）
	confFile := filepath.Join(runDir, "mosquitto.conf")
	authEnabled := mqttAuthEnabled()
	anonValue := "true"
	if authEnabled {
		anonValue = "false"
	}
	authBlock := authPluginBlock(authEnabled)
	// 开启认证前确保密码文件存在且对 mosquitto(nobody) 可读
	if authEnabled {
		if _, err := os.Stat(PasswdFile); os.IsNotExist(err) {
			os.WriteFile(PasswdFile, []byte(""), 0644)
		}
		os.Chmod(PasswdFile, 0644)
		// 确保后端内部账号存在（上次运行可能已生成，密码在数据库 settings 中）
		ensureInternalMQTTUser(true)
	}
	// 桥接配置目录：确保存在后由 mosquitto 通过 include_dir 加载，使 /api/bridges 添加的桥接真正生效。
	// mosquitto 2.x drop 到 nobody，目录需对 nobody 可读（0755）。
	if BridgeConfDir != "" {
		os.MkdirAll(BridgeConfDir, 0755)
		os.Chmod(BridgeConfDir, 0755)
	}
	includeLine := ""
	if BridgeConfDir != "" {
		includeLine = "include_dir " + BridgeConfDir + "\n"
	}
	// ACL 插件行已并入 authPluginBlock（按 ACL 文件内容决定是否加载）
	conf := fmt.Sprintf(`pid_file %s
persistence true
persistence_location %s
%s%slistener 1883
allow_anonymous %s
listener 8883
protocol mqtt
certfile %s
keyfile %s
tls_version tlsv1.2
listener 8080
protocol websockets
allow_anonymous %s
log_dest file %s
log_dest stdout
`, filepath.Join(runDir, "data", "mosquitto.pid"),
		filepath.Join(runDir, "data")+"/",
		authBlock, includeLine, anonValue,
		certFile, keyFile,
		anonValue,
		filepath.Join(runDir, "log")+"/mosquitto.log")
	os.WriteFile(confFile, []byte(conf), 0644)

	// 设置动态库路径（打包的 libs/ 目录，仅含 libssl/libcrypto/libcjson 等第三方库）
	// 自愈：旧版打包误将构建机 glibc 核心库（libc/libm/ld-linux 等）打入 libs/，
	// 在 glibc 版本不同的机器上会导致 "symbol lookup error: GLIBC_PRIVATE"，
	// mosquitto 启动即崩。glibc 必须使用系统自带版本，启动前清除旧包残留。
	libDir := filepath.Join(baseDir, "libs")
	if _, err := os.Stat(libDir); err == nil {
		glibcPatterns := []string{
			"libc.so.*", "libm.so.*", "libpthread*", "libdl.so.*", "librt.so.*",
			"libresolv.so.*", "libnsl.so.*", "libnss_*", "libutil.so.*",
			"libanl.so.*", "libcrypt.so.*", "libmvec.so.*", "ld-linux*",
		}
		for _, pat := range glibcPatterns {
			matches, _ := filepath.Glob(filepath.Join(libDir, pat))
			for _, m := range matches {
				if err := os.Remove(m); err == nil {
					log.Printf("已移除误打包的系统库 %s（glibc 核心库不可分发，mosquitto 将使用系统版本）", filepath.Base(m))
				}
			}
		}
		os.Setenv("LD_LIBRARY_PATH", libDir+":"+os.Getenv("LD_LIBRARY_PATH"))
	}

	// 启动 mosquitto
	mosquittoCmd = exec.Command(mosqBin, "-c", confFile)
	mosquittoCmd.Stdout = os.Stdout
	mosquittoCmd.Stderr = os.Stderr
	if err := mosquittoCmd.Start(); err != nil {
		log.Fatalf("启动 mosquitto 失败: %v", err)
	}
	mosquittoStartTime = time.Now()
	log.Printf("Mosquitto Broker 已启动 (PID: %d)", mosquittoCmd.Process.Pid)
}

// setupSignalHandler 只注册一次；start/restart 会重复调用 bootstrap，不能每次都注册信号处理器。
var signalOnce sync.Once

func setupSignalHandler() {
	signalOnce.Do(func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			log.Println("正在停止 Mosquitto Broker...")
			if mosquittoCmd != nil && mosquittoCmd.Process != nil {
				mosquittoCmd.Process.Kill()
				mosquittoCmd.Wait()
			}
			os.Exit(0)
		}()
	})
}

func generateSelfSignedCert(certFile, keyFile string) error {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}

	serialNumber, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject:      pkix.Name{CommonName: "mosquitto-webui"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return err
	}

	certOut, err := os.Create(certFile)
	if err != nil {
		return err
	}
	pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	certOut.Close()

	// mosquitto 2.x 启动后 drop 到 nobody 读取私钥，0644 保证其可读；
	// 该证书仅用于本地 8883 TLS，非公网私钥分发场景。
	keyOut, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	pem.Encode(keyOut, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	keyOut.Close()
	// 显式 chmod，避免 umask 收窄权限导致 mosquitto(nobody) 读取失败。
	os.Chmod(keyFile, 0644)

	return nil
}

// fileExists 判断路径是否为存在的文件（目录返回 false）
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// setupRuntimePaths 将所有运行时路径相对化到可执行文件同目录，
// 供自包含（tar.gz）与系统（deb）两种部署共用，避免硬编码 /etc、/var 在非 root 部署下失败。
// 必须在 bootstrapMosquitto() 之前调用：bootstrap 写 mosquitto.conf 时需要 BridgeConfDir。
func setupRuntimePaths() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	// deb 安装在 /opt/mosquitto，postinst 会建软链 /usr/local/bin/mosquitto-webui 便于命令行启动；
	// 经软链启动时需解析真实路径，否则 exeDir 会指向软链所在目录导致 data/ 放错位置
	if resolved, linkErr := filepath.EvalSymlinks(exe); linkErr == nil {
		exe = resolved
	}
	exeDir := filepath.Dir(exe)
	dataDir := filepath.Join(exeDir, "data")
	os.MkdirAll(dataDir, 0755)

	DBPath = filepath.Join(dataDir, "webui.db")

	// 系统配置回退路径相对化：自包含布局下 conf 与二进制同目录
	MosqConf = filepath.Join(exeDir, "mosquitto.conf")

	// WebUI 静态文件布局因安装方式不同：
	//   - tar.gz 自包含：exeDir/webui（与二进制同目录）
	//   - .deb 安装（>=2.1.4-1.2.0）：/opt/mosquitto/webui（同目录布局，一般走 exeDir 命中）
	//   - 旧版 .deb 安装：/usr/local/share/mosquitto-webui
	WebuiDir = filepath.Join(exeDir, "webui")
	for _, candidate := range []string{
		filepath.Join(exeDir, "webui"),
		"/opt/mosquitto/webui",
		"/usr/local/share/mosquitto-webui",
	} {
		if _, statErr := os.Stat(filepath.Join(candidate, "index.html")); statErr == nil {
			WebuiDir = candidate
			break
		}
	}

	// 用户管理：密码文件相对化到 data/passwd（mosquitto 2.x drop 到 nobody 需 0644 可读）
	PasswdFile = filepath.Join(dataDir, "passwd")
	if _, err := os.Stat(PasswdFile); os.IsNotExist(err) {
		os.WriteFile(PasswdFile, []byte(""), 0644)
	}
	os.Chmod(PasswdFile, 0644)

	// 桥接配置相对化到 data/bridges（mosquitto.conf 用 include_dir 指向它）
	BridgeConfDir = filepath.Join(dataDir, "bridges")
	os.MkdirAll(BridgeConfDir, 0755)

	// 动态安全数据库相对化到 data/dynamic-security.json
	SecDB = filepath.Join(dataDir, "dynamic-security.json")

	// 备份目录相对化到 data/backups
	BackupDir = filepath.Join(dataDir, "backups")
	os.MkdirAll(BackupDir, 0755)

	// 补齐页面所需路径：ACL 文件、配置历史快照、可选插件目录
	ACLFile = filepath.Join(dataDir, "acl.conf")
	ConfigHistoryDir = filepath.Join(dataDir, "config-history")
	os.MkdirAll(ConfigHistoryDir, 0755)
	PluginDir = filepath.Join(dataDir, "plugins")
	os.MkdirAll(PluginDir, 0755)

	// 官方插件目录：exe 同目录 lib/（打包产物携带 mosquitto_password_file 等 .so）
	if exe, err := os.Executable(); err == nil {
		WebuiPluginDir = filepath.Join(filepath.Dir(exe), "lib")
	}
}

func main() {

	// 退出信号处理器只注册一次（start/restart 会重复调用 bootstrap）
	setupSignalHandler()

	// 先设置所有运行时路径（须在 bootstrap 之前，bootstrap 写 conf 时依赖 BridgeConfDir）
	setupRuntimePaths()

	// 启动 Mosquitto Broker
	bootstrapMosquitto()

	// 初始化数据库

	if err := initDB(); err != nil {

		log.Fatalf("数据库初始化失败: %v", err)

	}

	defer db.Close()

	// 启动 MQTT 订阅

	go startMQTTSubscriber()

	// 注册路由

	mux := http.NewServeMux()

	// API 路由

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {

		switch r.Method {

		case http.MethodGet:

			handleGet(w, r)

		case http.MethodPost:

			handlePost(w, r)

		case http.MethodDelete:

			handleDelete(w, r)

		case http.MethodOptions:

			handleOptions(w, r)

		default:

			writeJSON(w, map[string]interface{}{"error": "Method not allowed"}, 405)

		}

	})

	// 静态文件

	mux.HandleFunc("/", serveStatic)

	addr := fmt.Sprintf("%s:%d", Host, Port)

	fmt.Printf("Mosquitto Web UI 后端启动于 http://%s\n", addr)

	fmt.Printf("数据库: %s\n", DBPath)

	fmt.Printf("默认账号: admin / admin123 (首次登录后请修改密码)\n")

	log.Fatal(http.ListenAndServe(addr, mux))

}

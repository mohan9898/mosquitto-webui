package main



import (

	"crypto/rand"
	"crypto/rsa"

	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"

	"database/sql"

	"encoding/json"
	"encoding/pem"

	"fmt"

	"io"

	"log"
	"math/big"

	"net/http"

	"os"

	"os/exec"
	"os/signal"

	"path/filepath"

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

	Host          = "0.0.0.0"

	Port          = 8081

	MosqConf      = "/etc/mosquitto/mosquitto.conf"

	MosqBin       = "/usr/local/sbin/mosquitto"

	DBPath        = "/var/lib/mosquitto-webui/webui.db"

	JWTSecret     = getEnvDefault("JWT_SECRET", "mosquitto-webui-secret-2026-change-me")

	JWTExpireHrs  = 24

	PasswdFile    = "/etc/mosquitto/passwd"

	BridgeConfDir = "/etc/mosquitto/bridges"

	SecDB         = "/var/lib/mosquitto/dynamic-security.json"

	BackupDir     = "/var/backups/mosquitto-webui"

	WebuiDir      = "/usr/local/share/mosquitto-webui"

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

	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)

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

	if err != nil {

		return map[string]interface{}{"success": false, "message": "用户名或密码错误"}

	}

	if !verifyPassword(password, salt, pwHash) {

		return map[string]interface{}{"success": false, "message": "用户名或密码错误"}

	}

	token, err := jwtEncode(map[string]interface{}{

		"username": username,

		"role":     role,

	})

	if err != nil {

		return map[string]interface{}{"success": false, "message": "Token 生成失败"}

	}

	return map[string]interface{}{

		"success": true,

		"token":   token,

		"username": username,

		"role":    role,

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



func getMosquittoStatus() map[string]interface{} {

	out, err := runCmd("systemctl", "is-active", "mosquitto")

	if err != nil {

		return map[string]interface{}{"running": false, "status": "error", "error": err.Error()}

	}

	status := strings.TrimSpace(out)

	if status == "active" {

		uptime := getUptime()

		return map[string]interface{}{"running": true, "status": "running", "uptime": uptime}

	}

	if status == "inactive" {

		return map[string]interface{}{"running": false, "status": "stopped"}

	}

	return map[string]interface{}{"running": false, "status": status}

}



func getUptime() string {

	out, err := runCmd("systemctl", "show", "mosquitto", "--property=ActiveEnterTimestamp", "--value")

	if err != nil || strings.TrimSpace(out) == "" || strings.TrimSpace(out) == "n/a" {

		return "unknown"

	}

	return strings.TrimSpace(out)

}



func reloadMosquitto() map[string]interface{} {

	_, err := runCmd("systemctl", "reload", "mosquitto")

	if err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("重载失败: %v", err)}

	}

	return map[string]interface{}{"success": true, "message": "配置已重载"}

}



func restartMosquitto() map[string]interface{} {

	_, err := runCmd("systemctl", "restart", "mosquitto")

	if err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("重启失败: %v", err)}

	}

	return map[string]interface{}{"success": true, "message": "已重启"}

}



func startMosquitto() map[string]interface{} {

	_, err := runCmd("systemctl", "start", "mosquitto")

	if err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("启动失败: %v", err)}

	}

	return map[string]interface{}{"success": true, "message": "已启动"}

}



func stopMosquitto() map[string]interface{} {

	_, err := runCmd("systemctl", "stop", "mosquitto")

	if err != nil {

		return map[string]interface{}{"success": false, "message": fmt.Sprintf("停止失败: %v", err)}

	}

	return map[string]interface{}{"success": true, "message": "已停止"}

}



func getLogs() map[string]interface{} {

	logFile := "/var/log/mosquitto/mosquitto.log"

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



func getConfig() map[string]interface{} {

	data, err := os.ReadFile(MosqConf)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "config": string(data)}

}



func saveConfig(newConfig string) map[string]interface{} {

	err := os.WriteFile(MosqConf, []byte(newConfig), 0600)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": "配置已保存，请重载生效"}

}



func getListeners() map[string]interface{} {

	data, err := os.ReadFile(MosqConf)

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

					"port":   parts[1],

					"protocol": protocol,

					"raw":    line,

				})

			}

		}

	}

	return map[string]interface{}{"success": true, "listeners": listeners}

}



func getStats() map[string]interface{} {

	out, err := runCmd("systemctl", "status", "mosquitto")

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "output": out}

}



// ============ 用户管理 ============

func getUsers() map[string]interface{} {

	out, err := runCmd("mosquitto_passwd", "-l", PasswdFile)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	users := []map[string]string{}

	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {

		if strings.TrimSpace(line) != "" {

			users = append(users, map[string]string{"username": strings.TrimSpace(line)})

		}

	}

	return map[string]interface{}{"success": true, "users": users}

}



func addUser(username, password string) map[string]interface{} {

	_, err := runCmd("mosquitto_passwd", "-b", PasswdFile, username, password)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("用户 %s 已添加", username)}

}



func deleteUser(username string) map[string]interface{} {

	_, err := runCmd("mosquitto_passwd", "-D", PasswdFile, username)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("用户 %s 已删除", username)}

}



func changePassword(username, password string) map[string]interface{} {

	_, err := runCmd("mosquitto_passwd", "-b", PasswdFile, username, password)

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("用户 %s 密码已修改", username)}

}



// ============ 连接监控 ============

func getConnections() map[string]interface{} {

	// 按 MQTT 相关端口过滤

	out, err := runCmd("ss", "-tn", "state", "established",

		"( dport = :1883 or dport = :8883 or dport = :8080 )")

	if err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	clients := []map[string]string{}

	lines := strings.Split(strings.TrimSpace(out), "\n")

	for i := 1; i < len(lines); i++ {

		parts := strings.Fields(lines[i])

		if len(parts) >= 4 {

			ipPort := parts[3]

			ip := ipPort

			if idx := strings.LastIndex(ipPort, ":"); idx >= 0 {

				ip = ipPort[:idx]

			}

			clients = append(clients, map[string]string{

				"client_id":  ipPort,

				"ip":         ip,

				"connected_at": "-",

				"username":   "-",

			})

		}

	}

	return map[string]interface{}{

		"success": true,

		"current":  len(clients),

		"total":    len(clients),

		"disconnected": 0,

		"bridges":  0,

		"clients":  clients,

	}

}



// ============ 桥接管理 ============

func getBridges() map[string]interface{} {

	bridges := []map[string]string{}

	entries, err := os.ReadDir(BridgeConfDir)

	if err == nil {

		for _, e := range entries {

			if strings.HasSuffix(e.Name(), ".conf") {

				bridges = append(bridges, map[string]string{

					"name":        strings.TrimSuffix(e.Name(), ".conf"),

					"address":     "-",

					"topic":       "-",

					"local_topic": "-",

					"status":     "unknown",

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

	if topic != "" {

		content += fmt.Sprintf("topic %s %s\n", topic, localTopic)

	}

	if direction == "both" {

		content += "topic both\n"

	}

	if err := os.WriteFile(confPath, []byte(content), 0640); err != nil {

		return map[string]interface{}{"success": false, "message": err.Error()}

	}

	return map[string]interface{}{"success": true, "message": fmt.Sprintf("桥接 %s 已添加", name)}

}



func deleteBridge(name string) map[string]interface{} {

	confPath := filepath.Join(BridgeConfDir, name+".conf")

	if _, err := os.Stat(confPath); err == nil {

		os.Remove(confPath)

	}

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

		"roles":   len(roles),

		"users":   len(users),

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

				"name":        rm["name"],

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

		"name":        name,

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

				"topic":  topic,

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

				"id":   strings.TrimSuffix(e.Name(), ".tar.gz"),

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

		files = append(files, MosqConf)

		files = append(files, PasswdFile)

	}

	if typ == "data" || typ == "all" {

		files = append(files, "/var/lib/mosquitto")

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

		"os_name":  getOSName(),

		"os_version": getOSVersion(),

		"kernel":   getKernelVersion(),

		"arch":     getArch(),

		"python_version": "N/A (Go backend)",

		"mosquitto_version": getMosquittoVersion(),

		"uptime":   getUptime(),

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



func handleLogin(w http.ResponseWriter, r *http.Request) {

	data := readBody(w, r)

	username, _ := data["username"].(string)

	password, _ := data["password"].(string)

	writeJSON(w, apiLogin(username, password), 200)

}



func handleRegister(w http.ResponseWriter, r *http.Request) {

	data := readBody(w, r)

	username, _ := data["username"].(string)

	password, _ := data["password"].(string)

	writeJSON(w, apiRegister(username, password), 200)

}



func handleChangePassword(w http.ResponseWriter, r *http.Request) {

	claims, ok := requireAuth(r)

	if !ok {

		writeJSON(w, map[string]interface{}{"success": false, "message": "未登录"}, 401)

		return

	}

	data := readBody(w, r)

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

	default:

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

		handleLogin(w, r)

		return

	case "/api/auth/register":

		handleRegister(w, r)

		return

	case "/api/auth/change-password":

		handleChangePassword(w, r)

		return

	}



	// 需要认证

	_, ok := requireAuth(r)

	if !ok {

		writeJSON(w, map[string]interface{}{"success": false, "message": "未登录"}, 401)

		return

	}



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

	Topic   string `json:"topic"`

	Payload string `json:"payload"`

	QoS     int    `json:"qos"`

	Time    string `json:"time"`

}



func startMQTTSubscriber() {

	opts := paho.NewClientOptions()

	opts.AddBroker("tcp://localhost:1883")

	opts.SetClientID("mosquitto-webui-backend")

	opts.SetAutoReconnect(true)

	opts.SetConnectRetry(true)



	opts.OnConnect = func(c paho.Client) {

		log.Println("[MQTT] 已连接到 Mosquitto Broker")

		if token := c.Subscribe("mosquitto/webui/#", 0, mqttMessageHandler); token.Wait() && token.Error() != nil {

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

		Topic:   msg.Topic(),

		Payload: string(msg.Payload()),

		QoS:     int(msg.Qos()),

		Time:    time.Now().Format("2006-01-02 15:04:05"),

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

func startMosquitto() {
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
	os.MkdirAll(filepath.Join(runDir, "certs"), 0755)
	os.MkdirAll(filepath.Join(runDir, "data"), 0755)
	os.MkdirAll(filepath.Join(runDir, "log"), 0755)

	// 生成 TLS 证书（首次运行）
	certFile := filepath.Join(runDir, "certs", "server.crt")
	keyFile := filepath.Join(runDir, "certs", "server.key")
	if _, err := os.Stat(certFile); os.IsNotExist(err) {
		log.Println("生成自签名 TLS 证书...")
		if err := generateSelfSignedCert(certFile, keyFile); err != nil {
			log.Fatalf("证书生成失败: %v", err)
		}
	}

	// 写 mosquitto.conf
	confFile := filepath.Join(runDir, "mosquitto.conf")
	conf := fmt.Sprintf(`pid_file %s
persistence true
persistence_location %s
listener 1883
allow_anonymous true
listener 8883
protocol mqtt
certfile %s
keyfile %s
tls_version tlsv1.2
listener 8080
protocol websockets
allow_anonymous true
log_dest file %s
log_dest stdout
`, filepath.Join(runDir, "mosquitto.pid"),
		filepath.Join(runDir, "data")+"/",
		certFile, keyFile,
		filepath.Join(runDir, "log")+"/mosquitto.log")
	os.WriteFile(confFile, []byte(conf), 0644)

	// 启动 mosquitto
	mosquittoCmd = exec.Command(mosqBin, "-c", confFile)
	mosquittoCmd.Stdout = os.Stdout
	mosquittoCmd.Stderr = os.Stderr
	if err := mosquittoCmd.Start(); err != nil {
		log.Fatalf("启动 mosquitto 失败: %v", err)
	}
	log.Printf("Mosquitto Broker 已启动 (PID: %d)", mosquittoCmd.Process.Pid)

	// 信号处理：退出时 kill mosquitto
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
		KeyUsage:    x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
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

	keyOut, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	pem.Encode(keyOut, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	keyOut.Close()

	return nil
}

func main() {

	// 启动 Mosquitto Broker
	startMosquitto()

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


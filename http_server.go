/*
 * 云杉推拉流 YsLiver - HTTP服务器
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

// HTTPServer HTTP服务器结构体
type HTTPServer struct {
	manager    *StreamManager  // 流管理器
	sessionMgr *SessionManager // Session管理器
	configFile string          // 配置文件路径
	mu         sync.Mutex      // 互斥锁
	tokens     map[string]bool // CSRF token存储
	tokenMu    sync.RWMutex    // token读写锁
}

// NewHTTPServer 创建HTTP服务器
func NewHTTPServer(manager *StreamManager, configFile string) *HTTPServer {
	return &HTTPServer{
		manager:    manager,
		sessionMgr: NewSessionManager(),
		configFile: configFile,
		tokens:     make(map[string]bool),
	}
}

// generateToken 生成CSRF token
func (hs *HTTPServer) generateToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	hs.tokenMu.Lock()
	hs.tokens[token] = true
	hs.tokenMu.Unlock()
	return token
}

// validateToken 验证CSRF token
func (hs *HTTPServer) validateToken(token string) bool {
	hs.tokenMu.RLock()
	defer hs.tokenMu.RUnlock()
	return hs.tokens[token]
}

// checkAuth 检查用户认证
func (hs *HTTPServer) checkAuth(w http.ResponseWriter, r *http.Request) bool {
	cookie, err := r.Cookie("session")
	if err != nil || !hs.sessionMgr.validateSession(cookie.Value) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return false
	}
	return true
}

// checkToken 检查CSRF token（用于POST/PUT/DELETE请求）
func (hs *HTTPServer) checkToken(w http.ResponseWriter, r *http.Request) bool {
	token := r.Header.Get("X-CSRF-Token")
	if token == "" {
		// 尝试从表单获取
		token = r.FormValue("csrf_token")
	}
	if !hs.validateToken(token) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "CSRF token验证失败",
		})
		return false
	}
	return true
}

// handleLogin 处理登录请求
func (hs *HTTPServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		// 读取登录页面
		data, err := os.ReadFile("www/login.html")
		if err != nil {
			http.Error(w, "无法加载登录页面", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
		return
	}

	// POST请求：验证用户名密码
	username := r.FormValue("username")
	password := r.FormValue("password")

	config := hs.manager.GetConfig()
	if username == config.HTTP.Username && password == config.HTTP.Password {
		sessionID := hs.sessionMgr.createSession()
		http.SetCookie(w, &http.Cookie{
			Name:     "session",
			Value:    sessionID,
			Path:     "/",
			MaxAge:   86400,
			HttpOnly: true,
		})
		http.Redirect(w, r, "/", http.StatusFound)
	} else {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "用户名或密码错误",
		})
	}
}

// handleAPILogin 处理API登录请求
func (hs *HTTPServer) handleAPILogin(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")

	config := hs.manager.GetConfig()
	if username == config.HTTP.Username && password == config.HTTP.Password {
		sessionID := hs.sessionMgr.createSession()
		http.SetCookie(w, &http.Cookie{
			Name:     "session",
			Value:    sessionID,
			Path:     "/",
			MaxAge:   86400,
			HttpOnly: true,
		})
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"token":   hs.generateToken(), // 返回CSRF token
		})
	} else {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": "用户名或密码错误",
		})
	}
}

// handleIndex 处理主页面请求
func (hs *HTTPServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if !hs.checkAuth(w, r) {
		return
	}

	// 读取主页面
	data, err := os.ReadFile("www/index.html")
	if err != nil {
		http.Error(w, "无法加载主页面", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// handleLogout 处理退出登录
func (hs *HTTPServer) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

// handleAPIConfig 处理配置获取请求
func (hs *HTTPServer) handleAPIConfig(w http.ResponseWriter, r *http.Request) {
	if !hs.checkAuth(w, r) {
		return
	}

	config := hs.manager.GetConfig()
	w.Header().Set("Content-Type", "application/json")
	// 返回配置和新的CSRF token
	json.NewEncoder(w).Encode(map[string]interface{}{
		"http":    config.HTTP,
		"streams": config.Streams,
		"token":   hs.generateToken(),
	})
}

// handleAPIStatus 处理系统状态请求
func (hs *HTTPServer) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	if !hs.checkAuth(w, r) {
		return
	}

	status := hs.manager.GetStatus()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

// handleWebSocket 处理WebSocket连接
func (hs *HTTPServer) handleWebSocket(ws *websocket.Conn) {
	// 验证session（从Cookie获取）
	sessionCookie, err := ws.Request().Cookie("session")
	if err != nil || !hs.sessionMgr.validateSession(sessionCookie.Value) {
		ws.Close()
		return
	}

	// 每秒发送一次状态更新
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	// 发送初始状态
	status := hs.manager.GetStatus()
	if err := websocket.JSON.Send(ws, status); err != nil {
		return
	}

	// 定时发送状态更新
	for range ticker.C {
		status := hs.manager.GetStatus()
		if err := websocket.JSON.Send(ws, status); err != nil {
			return
		}
	}
}

// handleAPIStreams 处理流配置管理请求
func (hs *HTTPServer) handleAPIStreams(w http.ResponseWriter, r *http.Request) {
	if !hs.checkAuth(w, r) {
		return
	}

	config := hs.manager.GetConfig()

	switch r.Method {
	case "GET":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"streams": config.Streams,
			"token":   hs.generateToken(),
		})

	case "POST":
		// 验证CSRF token
		if !hs.checkToken(w, r) {
			return
		}

		var newStream StreamConfig
		if err := json.NewDecoder(r.Body).Decode(&newStream); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		config.Streams = append(config.Streams, newStream)
		if err := saveConfig(hs.configFile, config); err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": err.Error(),
			})
			return
		}

		hs.manager.ReloadConfig(config)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
		})

	case "PUT":
		// 验证CSRF token
		if !hs.checkToken(w, r) {
			return
		}

		var req struct {
			Idx      int      `json:"idx"`
			PullURL  string   `json:"pull_url"`
			PushURLs []string `json:"push_urls"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if req.Idx < 0 || req.Idx >= len(config.Streams) {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "无效的流索引",
			})
			return
		}

		if len(req.PushURLs) > 3 {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "推流地址最多3个",
			})
			return
		}

		config.Streams[req.Idx].PullURL = req.PullURL
		config.Streams[req.Idx].PushURLs = req.PushURLs

		if err := saveConfig(hs.configFile, config); err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": err.Error(),
			})
			return
		}

		hs.manager.ReloadConfig(config)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
		})

	case "DELETE":
		// 验证CSRF token
		if !hs.checkToken(w, r) {
			return
		}

		var req struct {
			Idx int `json:"idx"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if req.Idx < 0 || req.Idx >= len(config.Streams) {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "无效的流索引",
			})
			return
		}

		config.Streams = append(config.Streams[:req.Idx], config.Streams[req.Idx+1:]...)

		if err := saveConfig(hs.configFile, config); err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": err.Error(),
			})
			return
		}

		hs.manager.ReloadConfig(config)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
		})
	}
}

// handleAPISettings 处理系统设置请求
func (hs *HTTPServer) handleAPISettings(w http.ResponseWriter, r *http.Request) {
	if !hs.checkAuth(w, r) {
		return
	}

	if r.Method != "PUT" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// 验证CSRF token
	if !hs.checkToken(w, r) {
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Port     int    `json:"port"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	config := hs.manager.GetConfig()
	if req.Username != "" {
		config.HTTP.Username = req.Username
	}
	if req.Password != "" {
		config.HTTP.Password = req.Password
	}
	if req.Port > 0 {
		config.HTTP.Port = req.Port
	}

	if err := saveConfig(hs.configFile, config); err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
	})
}

// Start 启动HTTP服务器
func (hs *HTTPServer) Start() error {
	// 静态文件服务
	fs := http.FileServer(http.Dir("www/static"))
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	// 路由
	http.HandleFunc("/login", hs.handleLogin)
	http.HandleFunc("/api/login", hs.handleAPILogin)
	http.HandleFunc("/logout", hs.handleLogout)
	http.HandleFunc("/", hs.handleIndex)
	http.HandleFunc("/api/config", hs.handleAPIConfig)
	http.HandleFunc("/api/status", hs.handleAPIStatus)
	http.HandleFunc("/api/config/streams", hs.handleAPIStreams)
	http.HandleFunc("/api/config/settings", hs.handleAPISettings)
	// WebSocket路由
	http.Handle("/ws/status", websocket.Handler(hs.handleWebSocket))

	config := hs.manager.GetConfig()
	addr := fmt.Sprintf(":%d", config.HTTP.Port)
	fmt.Printf("[HTTP] 启动Web服务，地址: http://127.0.0.1%s\n", addr)
	return http.ListenAndServe(addr, nil)
}

/*
 * 云杉推拉流 YsLiver - Session管理
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// SessionManager Session管理器
type SessionManager struct {
	sessions map[string]time.Time // session ID -> 过期时间
	mu       sync.Mutex           // 互斥锁
}

// NewSessionManager 创建Session管理器
func NewSessionManager() *SessionManager {
	sm := &SessionManager{
		sessions: make(map[string]time.Time),
	}
	// 定期清理过期session
	go sm.cleanup()
	return sm
}

// createSession 创建新的session
func (sm *SessionManager) createSession() string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	// 生成随机session ID
	b := make([]byte, 16)
	rand.Read(b)
	sessionID := hex.EncodeToString(b)
	// 设置24小时过期
	sm.sessions[sessionID] = time.Now().Add(24 * time.Hour)
	return sessionID
}

// validateSession 验证session是否有效
func (sm *SessionManager) validateSession(sessionID string) bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	expire, exists := sm.sessions[sessionID]
	if !exists {
		return false
	}
	// 检查是否过期
	if time.Now().After(expire) {
		delete(sm.sessions, sessionID)
		return false
	}
	return true
}

// cleanup 定期清理过期session
func (sm *SessionManager) cleanup() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for range ticker.C {
		sm.mu.Lock()
		now := time.Now()
		for sessionID, expire := range sm.sessions {
			if now.After(expire) {
				delete(sm.sessions, sessionID)
			}
		}
		sm.mu.Unlock()
	}
}

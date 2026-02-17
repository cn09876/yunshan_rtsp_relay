/*
 * 云杉推拉流 YsLiver - 流管理器
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// StreamManager 多路流管理器
type StreamManager struct {
	relays             []*StreamRelay     // 所有流转发实例
	ctx                context.Context    // 上下文
	cancel             context.CancelFunc // 取消函数
	startTime          time.Time          // 启动时间
	mu                 sync.Mutex         // 互斥锁
	totalPullBytes     int64              // 总拉流字节数
	totalPushBytes     int64              // 总推流字节数
	lastTotalPullBytes int64              // 上次总拉流字节数（用于计算速率）
	lastTotalPushBytes int64              // 上次总推流字节数（用于计算速率）
	config             *Config            // 配置信息
	configMu           sync.RWMutex       // 配置读写锁
}

// NewStreamManager 创建流管理器
func NewStreamManager(config *Config) *StreamManager {
	ctx, cancel := context.WithCancel(context.Background())
	manager := &StreamManager{
		ctx:       ctx,
		cancel:    cancel,
		startTime: time.Now(),
		config:    config,
	}

	// 创建各路拉流转推
	for i, streamConfig := range config.Streams {
		relay := NewStreamRelay(i+1, streamConfig.PullURL, streamConfig.PushURLs)
		manager.relays = append(manager.relays, relay)
	}

	return manager
}

// ReloadConfig 重新加载配置
func (sm *StreamManager) ReloadConfig(config *Config) {
	sm.configMu.Lock()
	defer sm.configMu.Unlock()

	// 停止所有现有流
	for _, relay := range sm.relays {
		relay.Stop()
	}

	// 更新配置
	sm.config = config

	// 重新创建流
	sm.relays = nil
	for i, streamConfig := range config.Streams {
		relay := NewStreamRelay(i+1, streamConfig.PullURL, streamConfig.PushURLs)
		sm.relays = append(sm.relays, relay)
		relay.Start()
	}
}

// GetConfig 获取配置（线程安全）
func (sm *StreamManager) GetConfig() *Config {
	sm.configMu.RLock()
	defer sm.configMu.RUnlock()
	return sm.config
}

// GetStatus 获取系统状态（用于API和WebSocket）
func (sm *StreamManager) GetStatus() map[string]interface{} {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	uptime := time.Since(sm.startTime)
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// 收集各路流状态并计算速率
	streamsStatus := []map[string]interface{}{}
	totalPullBytes := int64(0)
	totalPushBytes := int64(0)

	for _, relay := range sm.relays {
		relay.mu.Lock()

		// 拉流状态
		currentPullBytes := atomic.LoadInt64(&relay.pullBytes)
		pullRate := currentPullBytes - relay.lastPullBytes
		relay.lastPullBytes = currentPullBytes
		totalPullBytes += currentPullBytes

		// 推流状态
		pushStatuses := []map[string]interface{}{}
		for i := range relay.pushURLs {
			currentPushBytes := atomic.LoadInt64(&relay.pushBytes[i])
			pushRate := currentPushBytes - relay.lastPushBytes[i]
			relay.lastPushBytes[i] = currentPushBytes
			totalPushBytes += currentPushBytes

			pushStatuses = append(pushStatuses, map[string]interface{}{
				"status": relay.pushStatus[i],
				"rate":   formatBytes(pushRate),
			})
		}

		streamsStatus = append(streamsStatus, map[string]interface{}{
			"id":          relay.id,
			"codec_type":  relay.codecType,
			"pull_status": relay.pullStatus,
			"pull_rate":   formatBytes(pullRate),
			"push_count":  len(relay.pushURLs),
			"push_status": pushStatuses,
		})

		relay.mu.Unlock()
	}

	// 更新总字节数并计算总速率
	sm.totalPullBytes = totalPullBytes
	sm.totalPushBytes = totalPushBytes
	totalPullRate := sm.totalPullBytes - sm.lastTotalPullBytes
	totalPushRate := sm.totalPushBytes - sm.lastTotalPushBytes
	sm.lastTotalPullBytes = sm.totalPullBytes
	sm.lastTotalPushBytes = sm.totalPushBytes

	return map[string]interface{}{
		"start_time":      sm.startTime.Format("2006-01-02 15:04:05"),
		"uptime":          fmt.Sprintf("%02d:%02d:%02d", int(uptime.Hours()), int(uptime.Minutes())%60, int(uptime.Seconds())%60),
		"cpu_cores":       runtime.NumCPU(),
		"goroutines":      runtime.NumGoroutine(),
		"memory_alloc":    formatMemory(m.Alloc),
		"total_pull_rate": formatBytes(totalPullRate),
		"total_push_rate": formatBytes(totalPushRate),
		"streams":         streamsStatus,
	}
}

// formatBytes 格式化字节数为可读格式
func formatBytes(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B/s", bytes)
	} else if bytes < 1024*1024 {
		return fmt.Sprintf("%.2f KB/s", float64(bytes)/1024)
	} else {
		return fmt.Sprintf("%.2f MB/s", float64(bytes)/(1024*1024))
	}
}

// formatMemory 格式化内存大小为可读格式
func formatMemory(bytes uint64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	} else if bytes < 1024*1024 {
		return fmt.Sprintf("%.2f KB", float64(bytes)/1024)
	} else if bytes < 1024*1024*1024 {
		return fmt.Sprintf("%.2f MB", float64(bytes)/(1024*1024))
	} else {
		return fmt.Sprintf("%.2f GB", float64(bytes)/(1024*1024*1024))
	}
}

// displayStatus 显示状态信息（使用ANSI转义码）
func (sm *StreamManager) displayStatus() {
	// 清屏并移动光标到左上角
	fmt.Print("\033[2J\033[H")

	// 显示程序信息
	fmt.Println("=" + strings.Repeat("=", 100) + "=")
	fmt.Println("RTSP 拉流转推程序 - 状态监控")
	fmt.Println("=" + strings.Repeat("=", 100) + "=")

	// 程序启动时间和运行时长
	uptime := time.Since(sm.startTime)
	hours := int(uptime.Hours())
	minutes := int(uptime.Minutes()) % 60
	seconds := int(uptime.Seconds()) % 60
	fmt.Printf("启动时间: %s | 运行时长: %02d:%02d:%02d\n",
		sm.startTime.Format("2006-01-02 15:04:05"), hours, minutes, seconds)

	// CPU和内存占用
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	cpuNum := runtime.NumCPU()
	fmt.Printf("CPU核心数: %d | 内存占用: %s\n",
		cpuNum, formatMemory(m.Alloc))

	fmt.Println(strings.Repeat("-", 102))

	// 总速率统计
	sm.mu.Lock()
	totalPullRate := sm.totalPullBytes - sm.lastTotalPullBytes
	totalPushRate := sm.totalPushBytes - sm.lastTotalPushBytes
	sm.lastTotalPullBytes = sm.totalPullBytes
	sm.lastTotalPushBytes = sm.totalPushBytes
	sm.mu.Unlock()

	fmt.Printf("总拉流速率: %s | 总推流速率: %s\n",
		formatBytes(totalPullRate), formatBytes(totalPushRate))
	fmt.Println(strings.Repeat("-", 102))

	// 各路流状态（不显示URL）
	fmt.Printf("%-5s | %-10s | %-8s | %-12s | %-5s | %-8s | %-12s\n",
		"ID", "编解码", "拉流状态", "拉流速率", "推流数", "推流状态", "推流速率")
	fmt.Println(strings.Repeat("-", 102))

	sm.mu.Lock()
	totalPullBytes := int64(0)
	totalPushBytes := int64(0)

	for _, relay := range sm.relays {
		relay.mu.Lock()

		// 拉流状态
		currentPullBytes := atomic.LoadInt64(&relay.pullBytes)
		pullRate := currentPullBytes - relay.lastPullBytes
		relay.lastPullBytes = currentPullBytes
		totalPullBytes += currentPullBytes

		// 编解码类型
		codecType := relay.codecType
		if codecType == "" {
			codecType = "未知"
		}

		// 推流信息
		pushCount := len(relay.pushURLs)
		pushStatusStr := ""
		pushRateStr := ""
		for i := range relay.pushURLs {
			currentPushBytes := atomic.LoadInt64(&relay.pushBytes[i])
			pushRate := currentPushBytes - relay.lastPushBytes[i]
			relay.lastPushBytes[i] = currentPushBytes
			totalPushBytes += currentPushBytes

			if i > 0 {
				pushStatusStr += " / "
				pushRateStr += " / "
			}
			pushStatusStr += relay.pushStatus[i]
			pushRateStr += formatBytes(pushRate)
		}

		// 显示流信息（不显示URL）
		fmt.Printf("%-5d | %-10s | %-8s | %-12s | %-5d | %-8s | %-12s\n",
			relay.id, codecType, relay.pullStatus, formatBytes(pullRate),
			pushCount, pushStatusStr, pushRateStr)

		relay.mu.Unlock()
	}

	sm.totalPullBytes = totalPullBytes
	sm.totalPushBytes = totalPushBytes
	sm.mu.Unlock()

	fmt.Println(strings.Repeat("=", 102))
	fmt.Println("按 Ctrl+C 退出")
}

// startDisplay 启动监控显示
func (sm *StreamManager) startDisplay() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-sm.ctx.Done():
			return
		case <-ticker.C:
			sm.displayStatus()
		}
	}
}

// Start 启动所有流
func (sm *StreamManager) Start() {
	// 启动所有拉流转推
	for _, relay := range sm.relays {
		relay.Start()
	}
	// 启动状态显示
	go sm.startDisplay()
}

// Stop 停止所有流
func (sm *StreamManager) Stop() {
	sm.cancel()
	for _, relay := range sm.relays {
		relay.Stop()
	}
}

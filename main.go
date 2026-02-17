/*
 * 云杉推拉流 YsLiver - 主程序
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	// 加载配置文件
	config, err := loadConfig("config.json")
	if err != nil {
		fmt.Printf("加载配置失败: %v\n", err)
		os.Exit(1)
	}

	// 创建流管理器
	manager := NewStreamManager(config)

	// 启动HTTP服务器
	httpServer := NewHTTPServer(manager, "config.json")
	go httpServer.Start()

	// 处理信号（Ctrl+C等）
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// 启动流管理器
	manager.Start()

	// 等待退出信号
	<-sigChan
	// 停止流管理器
	manager.Stop()
	// 等待资源清理
	time.Sleep(500 * time.Millisecond)

	// 清屏并显示退出信息
	fmt.Print("\033[2J\033[H")
	fmt.Println("程序已退出")
}

/*
 * 云杉推拉流 YsLiver - 配置文件管理
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// Config 配置结构体
type Config struct {
	HTTP    HTTPConfig     `json:"http"`    // HTTP服务器配置
	Streams []StreamConfig `json:"streams"` // 流配置列表
}

// HTTPConfig HTTP服务器配置
type HTTPConfig struct {
	Port     int    `json:"port"`     // HTTP端口
	Username string `json:"username"` // 用户名
	Password string `json:"password"` // 密码
}

// StreamConfig 流配置
type StreamConfig struct {
	PullURL  string   `json:"pull_url"`  // 拉流地址
	PushURLs []string `json:"push_urls"` // 推流地址列表（最多3个）
}

// loadConfig 加载配置文件
func loadConfig(filename string) (*Config, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %v", err)
	}

	var config Config
	err = json.Unmarshal(data, &config)
	if err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %v", err)
	}

	// 验证HTTP配置，设置默认值
	if config.HTTP.Port == 0 {
		config.HTTP.Port = 8080
	}
	if config.HTTP.Username == "" {
		config.HTTP.Username = "admin"
	}
	if config.HTTP.Password == "" {
		config.HTTP.Password = "admin123"
	}

	// 验证流配置（允许空流，但过滤掉）
	validStreams := []StreamConfig{}
	for i, stream := range config.Streams {
		// 跳过空的流配置
		if stream.PullURL == "" && len(stream.PushURLs) == 0 {
			continue
		}

		if stream.PullURL == "" {
			return nil, fmt.Errorf("流 %d 缺少拉流地址", i+1)
		}
		if len(stream.PushURLs) == 0 {
			return nil, fmt.Errorf("流 %d 缺少推流地址", i+1)
		}
		if len(stream.PushURLs) > 3 {
			return nil, fmt.Errorf("流 %d 推流地址超过3个", i+1)
		}
		validStreams = append(validStreams, stream)
	}

	config.Streams = validStreams

	// 如果没有有效流，至少允许一个空流用于添加
	if len(config.Streams) == 0 {
		config.Streams = []StreamConfig{{PullURL: "", PushURLs: []string{}}}
	}

	return &config, nil
}

// saveConfig 保存配置文件
func saveConfig(filename string, config *Config) error {
	// 过滤掉空的流配置
	validStreams := []StreamConfig{}
	for _, stream := range config.Streams {
		if stream.PullURL != "" || len(stream.PushURLs) > 0 {
			validStreams = append(validStreams, stream)
		}
	}
	config.Streams = validStreams

	// 使用缩进格式保存JSON，便于阅读
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %v", err)
	}

	err = os.WriteFile(filename, data, 0644)
	if err != nil {
		return fmt.Errorf("写入配置文件失败: %v", err)
	}

	return nil
}

# 云杉推拉流 YsLiver

[![Go Version](https://img.shields.io/badge/Go-1.24+-00ADD8?style=flat&logo=go)](https://golang.org/)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

一个基于Go语言开发的高性能RTSP流媒体拉流转推系统，支持多路流并发处理、Web管理界面和实时监控。

## ✨ 特性

- 🚀 **高性能**：无转码直推，直接转发RTP数据包，性能优异
- 🔄 **多路流管理**：支持同时管理多个RTSP拉流转推任务
- 📡 **一对多推流**：每个拉流源最多可推送到3个目标地址
- 🔁 **自动重连**：流中断后自动重试（2秒延迟）
- 📊 **实时监控**：控制台和Web界面实时显示流状态和速率
- 🌐 **Web管理界面**：提供友好的Web界面进行配置和管理
- 🔒 **安全认证**：支持登录认证和CSRF Token保护
- 📡 **WebSocket推送**：Web界面通过WebSocket实时推送状态更新
- 🎯 **零依赖**：不依赖ffmpeg等第三方工具，纯Go实现

## 📋 目录

- [快速开始](#快速开始)
- [安装](#安装)
- [配置](#配置)
- [使用方法](#使用方法)
- [Web界面](#web界面)
- [API文档](#api文档)
- [技术架构](#技术架构)
- [开发](#开发)
- [贡献](#贡献)
- [许可证](#许可证)

## 🚀 快速开始

### 前置要求

- Go 1.24+ (如果从源码编译)
- Windows/Linux/macOS

### 安装

#### 方式一：下载预编译版本

从 [Releases](https://github.com/your-repo/ysliver/releases) 下载对应平台的预编译版本。

#### 方式二：从源码编译

```bash
# 克隆仓库
git clone https://github.com/your-repo/ysliver.git
cd ysliver

# 编译
go build -o ysliver

# Windows
go build -o ysliver.exe
```

## ⚙️ 配置

### 配置文件格式

创建 `config.json` 文件：

```json
{
  "http": {
    "port": 8080,
    "username": "admin",
    "password": "admin123"
  },
  "streams": [
    {
      "pull_url": "rtsp://192.168.1.100:554/stream_1",
      "push_urls": [
        "rtsp://192.168.1.200:5544/live/stream1",
        "rtsp://192.168.1.200:5544/live/stream2"
      ]
    },
    {
      "pull_url": "rtsp://192.168.1.100:554/stream_2",
      "push_urls": [
        "rtsp://192.168.1.200:5544/live/stream3"
      ]
    }
  ]
}
```

### 配置说明

- **http.port**: Web服务端口，默认8080
- **http.username**: Web登录用户名
- **http.password**: Web登录密码
- **streams**: 流配置列表
  - **pull_url**: RTSP拉流地址
  - **push_urls**: RTSP推流地址列表（最多3个）

## 📖 使用方法

### 启动程序

```bash
# Linux/macOS
./ysliver

# Windows
ysliver.exe
```

程序启动后：
- 控制台会显示实时状态监控
- Web服务会在配置的端口启动（默认8080）

### 访问Web界面

打开浏览器访问：`http://localhost:8080`

使用配置的用户名和密码登录。

### 停止程序

按 `Ctrl+C` 优雅退出程序。

## 🌐 Web界面

### 系统状态

- 实时显示系统运行状态
- 显示各流的状态、速率、编解码类型
- WebSocket实时更新（每秒）

### 流配置

- 查看所有流配置
- 添加新流
- 修改流配置（拉流地址、推流地址）
- 删除流

### 系统设置

- 修改HTTP服务端口（需重启生效）

### 密码设置

- 修改登录用户名和密码

## 📡 API文档

### 认证

所有API（除登录接口）都需要通过Cookie中的Session进行认证。

### 接口列表

#### 获取配置

```http
GET /api/config
```

**响应**:
```json
{
  "http": {
    "port": 8080,
    "username": "admin",
    "password": "admin123"
  },
  "streams": [...],
  "token": "csrf_token"
}
```

#### 获取系统状态（HTTP）

```http
GET /api/status
```

**响应**:
```json
{
  "start_time": "2025-02-17 15:04:05",
  "uptime": "00:10:30",
  "cpu_cores": 8,
  "goroutines": 15,
  "memory_alloc": "12.34 MB",
  "total_pull_rate": "1.23 MB/s",
  "total_push_rate": "2.46 MB/s",
  "streams": [...]
}
```

#### WebSocket实时状态

```http
WS /ws/status
```

每秒推送一次系统状态（JSON格式）。

#### 添加流

```http
POST /api/config/streams
Content-Type: application/json
X-CSRF-Token: <token>

{
  "pull_url": "rtsp://...",
  "push_urls": ["rtsp://..."]
}
```

#### 更新流

```http
PUT /api/config/streams
Content-Type: application/json
X-CSRF-Token: <token>

{
  "idx": 0,
  "pull_url": "rtsp://...",
  "push_urls": ["rtsp://..."]
}
```

#### 删除流

```http
DELETE /api/config/streams
Content-Type: application/json
X-CSRF-Token: <token>

{
  "idx": 0
}
```

#### 更新系统设置

```http
PUT /api/config/settings
Content-Type: application/json
X-CSRF-Token: <token>

{
  "username": "newuser",
  "password": "newpass",
  "port": 8080
}
```

## 🏗️ 技术架构

### 技术栈

- **语言**: Go 1.24+
- **协议**: RTSP, RTP
- **Web**: HTTP, WebSocket
- **前端**: HTML, CSS, JavaScript

### 核心模块

- **config.go**: 配置管理
- **rtsp_client.go**: RTSP客户端（拉流/推流）
- **sdp.go**: SDP解析和生成
- **stream_relay.go**: 单路流转发
- **stream_manager.go**: 多路流管理
- **http_server.go**: HTTP服务器和WebSocket
- **session.go**: Session管理

### 数据流

```
RTSP源 → RTSPPullClient → Packet Channel → RTSPPushClient → RTSP目标
```

## 🔧 开发

### 项目结构

```
.
├── main.go              # 程序入口
├── config.go            # 配置管理
├── types.go             # 数据类型定义
├── sdp.go               # SDP处理
├── rtsp_client.go       # RTSP客户端
├── stream_relay.go      # 流转发
├── stream_manager.go    # 流管理器
├── session.go           # Session管理
├── http_server.go       # HTTP服务器
├── config.json          # 配置文件
├── go.mod               # Go模块
└── www/                 # Web前端
    ├── index.html
    ├── login.html
    └── static/
        ├── style.css
        ├── app.js
        └── login.js
```

### 构建

```bash
go build -o ysliver
```

### 运行测试

```bash
go test ./...
```

## 📝 功能说明

### RTSP协议支持

- ✅ DESCRIBE - 获取流描述
- ✅ SETUP - 建立传输通道
- ✅ PLAY - 开始播放（拉流）
- ✅ ANNOUNCE - 发布流描述（推流）
- ✅ RECORD - 开始录制（推流）
- ✅ TCP Interleaved模式

### 编解码支持

- ✅ H.264
- ✅ H.265/HEVC

### 传输模式

- ✅ TCP Interleaved（当前支持）
- ⏳ UDP（计划支持）

## ⚠️ 注意事项

1. **端口占用**: 确保配置的HTTP端口未被占用
2. **RTSP服务器**: 推流目标需要支持RTSP协议（如ZLM、EasyDarwin等）
3. **网络延迟**: 推流延迟取决于网络状况
4. **资源占用**: 多路流会占用更多CPU和内存资源

## 🐛 问题排查

### 流连接失败

1. 检查拉流地址是否可访问
2. 检查推流目标服务器是否正常运行
3. 检查网络连接
4. 查看控制台错误信息

### Web界面无法访问

1. 检查端口是否被占用
2. 检查防火墙设置
3. 查看程序启动日志

### 速率显示为0

1. 等待几秒让系统收集数据
2. 检查流是否正常传输
3. 查看控制台状态

## 🤝 贡献

欢迎贡献代码！请遵循以下步骤：

1. Fork 本仓库
2. 创建特性分支 (`git checkout -b feature/AmazingFeature`)
3. 提交更改 (`git commit -m 'Add some AmazingFeature'`)
4. 推送到分支 (`git push origin feature/AmazingFeature`)
5. 开启 Pull Request

## 📄 许可证

本项目采用 MIT 许可证 - 查看 [LICENSE](LICENSE) 文件了解详情。

## 👥 作者

- **谷雨** - *初始开发*

## 🙏 致谢

- 感谢所有贡献者的支持
- 感谢使用本项目的用户

## 📞 联系方式

- 问题反馈:cn09876 (微信)

## 🔗 相关链接

- [项目文档](project.md)

---

⭐ 如果这个项目对你有帮助，请给个Star！


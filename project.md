# 云杉推拉流 YsLiver - 技术开发总结

## 项目概述

**项目名称**：云杉推拉流 YsLiver  
**公司**：云杉数据  
**开发者**：谷雨  
**开发日期**：2025-02-17  
**项目类型**：RTSP流媒体转发系统

本项目是一个基于Go语言开发的RTSP流媒体拉流转推系统，支持从多个RTSP源拉取视频流，并同时推送到多个RTSP目标服务器。系统提供了Web管理界面，支持实时监控、配置管理和系统状态查看。

## 技术架构

### 技术栈

- **编程语言**：Go 1.24.0
- **网络协议**：RTSP (Real-Time Streaming Protocol)、RTP (Real-time Transport Protocol)
- **Web技术**：HTTP/WebSocket、HTML/CSS/JavaScript
- **数据格式**：JSON（配置文件）、SDP（Session Description Protocol）
- **依赖库**：
  - `golang.org/x/net/websocket`：WebSocket支持

### 核心特性

1. **多路流管理**：支持同时管理多个RTSP拉流转推任务
2. **一对多推流**：每个拉流源最多可推送到3个目标地址
3. **实时监控**：控制台和Web界面实时显示流状态和速率
4. **自动重连**：流中断后自动重试（2秒延迟）
5. **Web管理界面**：提供友好的Web界面进行配置和管理
6. **安全认证**：支持登录认证和CSRF Token保护

## 项目结构

```
G:\ff6\
├── main.go              # 程序入口
├── config.go            # 配置管理模块
├── types.go             # 自定义数据类型定义
├── sdp.go               # SDP解析和生成
├── rtsp_client.go       # RTSP客户端实现（拉流/推流）
├── stream_relay.go      # 单路流转发逻辑
├── stream_manager.go    # 多路流管理器
├── session.go           # Session管理
├── http_server.go       # HTTP服务器和WebSocket
├── config.json          # 配置文件
├── go.mod               # Go模块依赖
└── www/                 # Web前端文件
    ├── index.html       # 主页面
    ├── login.html       # 登录页面
    └── static/
        ├── style.css    # 样式文件
        ├── app.js       # 前端逻辑
        └── login.js     # 登录逻辑
```

## 核心模块详解

### 1. 配置管理模块 (config.go)

**功能**：
- 加载和保存JSON格式的配置文件
- 管理HTTP服务器配置（端口、用户名、密码）
- 管理流配置（拉流地址、推流地址列表）

**关键结构**：
```go
type Config struct {
    HTTP    HTTPConfig     // HTTP服务器配置
    Streams []StreamConfig // 流配置列表
}
```

### 2. RTSP客户端模块 (rtsp_client.go)

**功能**：
- 实现RTSP拉流客户端（RTSPPullClient）
- 实现RTSP推流客户端（RTSPPushClient）
- 支持TCP Interleaved模式传输RTP数据
- 处理RTSP协议交互（DESCRIBE、SETUP、PLAY、ANNOUNCE、RECORD）

**技术要点**：
- 使用TCP连接进行RTSP通信
- 支持H264/H265编解码
- TCP Interleaved模式：`$ + channel + length + RTP packet`
- 自动管理CSeq序列号和Session ID

### 3. SDP处理模块 (sdp.go)

**功能**：
- 解析SDP（Session Description Protocol）获取流信息
- 识别编解码类型（H264/H265）
- 提取payload type、rtpmap、fmtp等参数
- 生成SDP用于推流端

**关键函数**：
- `parseSDP()`：解析SDP字符串，提取流信息
- `generateSDP()`：根据流信息生成SDP字符串

### 4. 流转发模块 (stream_relay.go)

**功能**：
- 管理单路拉流转推的完整生命周期
- 拉流：从RTSP源拉取视频流
- 推流：将拉取的流推送到多个目标地址（最多3个）
- 数据转发：通过channel在拉流和推流之间传递数据包
- 状态监控：跟踪拉流/推流状态、字节数、重试次数

**关键结构**：
```go
type StreamRelay struct {
    id          int
    pullURL     string
    pushURLs    []string
    packetChans []chan Packet  // 数据包通道
    pullBytes   int64
    pushBytes   []int64
    // ...
}
```

**技术要点**：
- 使用goroutine并发处理拉流和多个推流
- 使用channel进行数据传递
- 使用atomic操作进行线程安全的字节计数
- 自动重连机制（2秒延迟）

### 5. 流管理器模块 (stream_manager.go)

**功能**：
- 管理多个StreamRelay实例
- 控制台状态显示（使用ANSI转义码）
- 提供API状态查询接口
- 统计总拉流/推流速率

**技术要点**：
- 使用ANSI转义码实现控制台固定位置显示
- 每秒刷新状态信息
- 线程安全的状态查询

### 6. HTTP服务器模块 (http_server.go)

**功能**：
- 提供Web管理界面
- RESTful API接口
- WebSocket实时状态推送
- Session管理和CSRF Token验证

**API接口**：
- `GET /api/config`：获取配置
- `GET /api/status`：获取系统状态（HTTP方式）
- `GET /ws/status`：WebSocket实时状态推送
- `POST /api/config/streams`：添加流
- `PUT /api/config/streams`：更新流
- `DELETE /api/config/streams`：删除流
- `PUT /api/config/settings`：更新系统设置

**技术要点**：
- 使用WebSocket实现实时状态推送（每秒更新）
- Session管理：基于Cookie的会话管理
- CSRF Token：保护POST/PUT/DELETE请求
- 静态文件服务：提供HTML/CSS/JS文件

### 7. Session管理模块 (session.go)

**功能**：
- 创建和管理用户Session
- Session验证
- 自动清理过期Session

**技术要点**：
- 使用随机生成的Session ID
- Session过期时间：24小时
- 定期清理过期Session（每小时）

### 8. 数据类型定义 (types.go)

**功能**：
- 定义自定义数据类型，替代joy4库的依赖

**关键类型**：
```go
type Packet struct {
    Idx  int8
    Data []byte
    Time time.Duration
}

type CodecData struct {
    CodecType int  // 0=H264, 1=H265
}
```

## 技术实现要点

### 1. RTSP协议实现

**拉流流程**：
1. TCP连接建立
2. DESCRIBE请求获取SDP
3. 解析SDP获取流信息
4. SETUP请求建立传输通道（TCP Interleaved）
5. PLAY请求开始播放
6. 读取RTP数据包并转发

**推流流程**：
1. TCP连接建立
2. ANNOUNCE请求发送SDP
3. SETUP请求建立传输通道
4. RECORD请求开始推流
5. 发送RTP数据包

### 2. RTP数据包处理

**RTP包结构**：
- 12字节RTP头
- 负载数据

**TCP Interleaved格式**：
```
$ + channel(1 byte) + length(2 bytes) + RTP packet
```

### 3. 并发处理

- 使用goroutine实现拉流和推流的并发处理
- 使用channel进行数据传递
- 使用mutex保护共享状态
- 使用atomic操作进行计数器更新

### 4. 状态监控

**控制台显示**：
- 使用ANSI转义码（`\033[2J\033[H`）清屏和定位
- 固定位置显示，每秒刷新

**Web显示**：
- WebSocket实时推送状态
- 前端自动更新显示

### 5. 错误处理和重试

- 流中断后自动重试（2秒延迟）
- 记录重试次数
- 状态信息实时更新

## 配置文件格式

```json
{
  "http": {
    "port": 8080,
    "username": "admin",
    "password": "admin123"
  },
  "streams": [
    {
      "pull_url": "rtsp://127.0.0.1:554/stream_1",
      "push_urls": [
        "rtsp://127.0.0.1:5544/live/lp26",
        "rtsp://127.0.0.1:5544/live/lp27"
      ]
    }
  ]
}
```

## Web界面功能

### 1. 系统状态页面
- 实时显示系统运行状态
- 显示各流的状态、速率
- WebSocket实时更新

### 2. 流配置页面
- 查看、添加、修改、删除流配置
- 支持最多3个推流地址

### 3. 系统设置页面
- 修改HTTP端口

### 4. 密码设置页面
- 修改登录用户名和密码

## 性能优化

1. **无转码直推**：直接转发RTP数据包，不进行编解码
2. **并发处理**：使用goroutine并发处理多个流
3. **缓冲channel**：使用带缓冲的channel（100个包）减少阻塞
4. **原子操作**：使用atomic操作进行计数器更新，避免锁竞争

## 安全特性

1. **登录认证**：基于Session的登录认证
2. **CSRF保护**：所有修改操作需要CSRF Token验证
3. **HttpOnly Cookie**：Session Cookie设置为HttpOnly，防止XSS攻击

## 开发历程

1. **初期**：实现基本的RTSP拉流转推功能
2. **中期**：添加多路流管理、控制台状态显示
3. **后期**：添加Web管理界面、WebSocket实时推送、安全认证

## 技术难点与解决方案

### 1. RTSP协议实现
**难点**：需要完整实现RTSP协议交互  
**解决**：参考RTSP标准，实现DESCRIBE、SETUP、PLAY、ANNOUNCE、RECORD等请求

### 2. TCP Interleaved模式
**难点**：RTP数据通过TCP连接传输，需要正确解析interleaved格式  
**解决**：实现interleaved格式解析：`$ + channel + length + RTP packet`

### 3. SDP解析
**难点**：需要从SDP中提取编解码信息  
**解决**：实现SDP解析器，提取rtpmap、fmtp等关键信息

### 4. 多路流并发管理
**难点**：需要管理多个流的生命周期，避免资源泄漏  
**解决**：使用context进行生命周期管理，使用channel进行数据传递

### 5. 实时状态显示
**难点**：控制台固定位置显示，Web实时更新  
**解决**：控制台使用ANSI转义码，Web使用WebSocket推送

## 未来改进方向

1. **UDP支持**：支持UDP模式的RTP传输
2. **转码功能**：可选添加转码功能
3. **录制功能**：支持流录制到文件
4. **更多协议**：支持RTMP、HTTP-FLV等协议
5. **集群支持**：支持多节点部署和负载均衡
6. **监控告警**：添加流异常告警功能

## 总结

本项目是一个功能完整的RTSP流媒体转发系统，采用Go语言开发，具有高性能、易维护的特点。系统实现了完整的RTSP协议支持，提供了友好的Web管理界面，支持多路流并发处理。通过自定义数据类型替代第三方库，减少了依赖，提高了代码的可控性。

项目代码结构清晰，模块化设计良好，注释完整，便于后续维护和扩展。


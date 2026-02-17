/*
 * 云杉推拉流 YsLiver - 流转发
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

)

const (
	retryDelay = 2 * time.Second // 重试延迟时间
)

// StreamRelay 单路拉流转推结构体
type StreamRelay struct {
	id             int                // 拉流ID
	pullURL        string             // 拉流地址
	pushURLs       []string           // 推流地址列表（最多3个）
	ctx            context.Context    // 上下文
	cancel         context.CancelFunc // 取消函数
	pullClient     *RTSPPullClient    // 拉流客户端
	pushClients    []*RTSPPushClient  // 多个推流客户端
	pullBytes      int64              // 拉流总字节数
	pushBytes      []int64            // 每个推流地址的字节数
	lastPullBytes  int64              // 上次拉流字节数（用于计算速率）
	lastPushBytes  []int64            // 上次推流字节数（用于计算速率）
	pullRetryCount int64              // 拉流重试次数
	pushRetryCount []int64            // 推流重试次数
	mu             sync.Mutex         // 互斥锁
	packetChans    []chan Packet   // 每个推流地址一个channel
	streams        []CodecData     // 流数据
	streamInfos    []StreamInfo     // 流信息
	pullStatus     string             // 拉流状态
	pushStatus     []string           // 推流状态
	codecType      string             // 编解码类型
}

// NewStreamRelay 创建流转发实例
func NewStreamRelay(id int, pullURL string, pushURLs []string) *StreamRelay {
	// 限制最多3个推流地址
	if len(pushURLs) > 3 {
		pushURLs = pushURLs[:3]
	}

	// 创建上下文
	ctx, cancel := context.WithCancel(context.Background())
	// 为每个推流地址创建channel
	packetChans := make([]chan Packet, len(pushURLs))
	for i := range packetChans {
		packetChans[i] = make(chan Packet, 100)
	}

	return &StreamRelay{
		id:             id,
		pullURL:        pullURL,
		pushURLs:       pushURLs,
		ctx:            ctx,
		cancel:         cancel,
		packetChans:    packetChans,
		pushBytes:      make([]int64, len(pushURLs)),
		lastPushBytes:  make([]int64, len(pushURLs)),
		pushRetryCount: make([]int64, len(pushURLs)),
		pushStatus:     make([]string, len(pushURLs)),
		pullStatus:     "未连接",
	}
}

// pullStream 拉流主循环
func (sr *StreamRelay) pullStream() {
	for {
		select {
		case <-sr.ctx.Done():
			return
		default:
		}

		// 增加重试计数
		atomic.AddInt64(&sr.pullRetryCount, 1)
		retryNum := atomic.LoadInt64(&sr.pullRetryCount)
		// 如果不是第一次，等待重试延迟
		if retryNum > 1 {
			fmt.Printf("[重试] 拉流连接中断，2秒后重试... (第%d次)\n", retryNum-1)
			time.Sleep(retryDelay)
		}

		// 更新状态为连接中
		sr.mu.Lock()
		sr.pullStatus = "连接中"
		sr.mu.Unlock()

		// 创建拉流客户端
		client, err := NewRTSPPullClient(sr.pullURL)
		if err != nil {
			fmt.Printf("[拉流] RTSP 连接失败: %v\n", err)
			continue
		}

		// 重置重试计数
		atomic.StoreInt64(&sr.pullRetryCount, 0)

		// 更新状态为已连接
		sr.mu.Lock()
		sr.pullClient = client
		sr.pullStatus = "已连接"
		sr.mu.Unlock()

		// 执行DESCRIBE获取SDP
		sdp, err := client.Describe()
		if err != nil {
			sr.mu.Lock()
			sr.pullStatus = "DESCRIBE失败"
			sr.pullClient = nil
			sr.mu.Unlock()
			client.Close()
			continue
		}

		// 解析SDP判断编解码类型和流信息
		streamInfos, err := parseSDP(sdp)
		if err != nil {
			sr.mu.Lock()
			sr.pullStatus = "解析SDP失败"
			sr.pullClient = nil
			sr.mu.Unlock()
			client.Close()
			continue
		}

		streamCount := len(streamInfos)
		if streamCount == 0 {
			sr.mu.Lock()
			sr.pullStatus = "未找到视频流"
			sr.pullClient = nil
			sr.mu.Unlock()
			client.Close()
			continue
		}

		// 保存编解码类型
		if len(streamInfos) > 0 {
			sr.mu.Lock()
			sr.codecType = streamInfos[0].codecType
			sr.mu.Unlock()
		}

		// 执行SETUP为每个流建立传输通道
		for i := 0; i < streamCount; i++ {
			err = client.Setup(i)
			if err != nil {
				sr.mu.Lock()
				sr.pullStatus = fmt.Sprintf("SETUP失败(流%d)", i)
				sr.pullClient = nil
				sr.mu.Unlock()
				client.Close()
				continue
			}
		}

		// 执行PLAY开始播放
		err = client.Play()
		if err != nil {
			sr.mu.Lock()
			sr.pullStatus = "PLAY失败"
			sr.pullClient = nil
			sr.mu.Unlock()
			client.Close()
			continue
		}

		// 创建虚拟的流信息（用于推流端）
		virtualStreams := make([]CodecData, streamCount)
		for i := range streamInfos {
			if streamInfos[i].codecType == "H265" {
				virtualStreams[i] = CodecData{CodecType: CodecH265}
			} else {
				virtualStreams[i] = CodecData{CodecType: CodecH264}
			}
		}

		// 保存流信息供推流端使用
		sr.mu.Lock()
		sr.streams = virtualStreams
		sr.streamInfos = streamInfos
		sr.pullStatus = "推流中"
		// 更新所有推流客户端的流信息
		for _, pushClient := range sr.pushClients {
			if pushClient != nil {
				pushClient.streams = virtualStreams
			}
		}
		sr.mu.Unlock()

		// 直接从TCP连接读取RTP数据包（TCP interleaved格式）
		for {
			select {
			case <-sr.ctx.Done():
				client.Close()
				return
			default:
			}

			// 读取TCP interleaved头：$ + channel + length (2 bytes)
			header := make([]byte, 4)
			_, err := io.ReadFull(client.brconn, header)
			if err != nil {
				if err != io.EOF {
					fmt.Printf("[拉流] 读取RTP头失败: %v\n", err)
				}
				break
			}

			// 检查是否是RTP数据包
			if header[0] != '$' {
				// 不是RTP数据包，可能是RTSP响应，跳过
				continue
			}

			// 解析通道号和长度
			channel := int(header[1])
			length := int(binary.BigEndian.Uint16(header[2:4]))

			// 读取RTP数据包
			rtpPacket := make([]byte, length)
			_, err = io.ReadFull(client.brconn, rtpPacket)
			if err != nil {
				fmt.Printf("[拉流] 读取RTP数据失败: %v\n", err)
				break
			}

			// 解析RTP包获取负载
			if len(rtpPacket) < 12 {
				continue
			}

			// RTP头是12字节，负载从第13字节开始
			payload := rtpPacket[12:]
			rtpTimestamp := binary.BigEndian.Uint32(rtpPacket[4:8])

			// 统计接收字节数
			atomic.AddInt64(&sr.pullBytes, int64(len(payload)))

			// 创建Packet用于转发到所有推流地址
			streamIndex := channel / 2
			pkt := Packet{
				Idx:  int8(streamIndex),
				Data: payload,
				Time: time.Duration(rtpTimestamp) * time.Second / 90000, // 假设90kHz
			}

			// 发送到所有推流channel
			for i := range sr.packetChans {
				select {
				case sr.packetChans[i] <- pkt:
				default:
					// channel满了，跳过这个推流地址
				}
			}
		}

		// 连接断开，清理资源
		client.Close()
		sr.mu.Lock()
		sr.pullClient = nil
		sr.pullStatus = "已断开"
		sr.mu.Unlock()
	}
}

// pushStreamSingle 单个推流地址的推流函数
func (sr *StreamRelay) pushStreamSingle(pushIndex int) {
	pushURL := sr.pushURLs[pushIndex]
	packetChan := sr.packetChans[pushIndex]

	for {
		select {
		case <-sr.ctx.Done():
			return
		default:
		}

		// 增加重试计数
		atomic.AddInt64(&sr.pushRetryCount[pushIndex], 1)
		retryNum := atomic.LoadInt64(&sr.pushRetryCount[pushIndex])
		// 如果不是第一次，等待重试延迟
		if retryNum > 1 {
			time.Sleep(retryDelay)
		}

		// 更新状态为连接中
		sr.mu.Lock()
		sr.pushStatus[pushIndex] = "连接中"
		sr.mu.Unlock()

		// 创建推流客户端
		client, err := NewRTSPPushClient(pushURL)
		if err != nil {
			sr.mu.Lock()
			sr.pushStatus[pushIndex] = "连接失败"
			sr.mu.Unlock()
			continue
		}

		// 等待拉流端准备好流信息
		maxWait := 30 // 最多等待3秒
		waited := 0
		for {
			select {
			case <-sr.ctx.Done():
				client.Close()
				return
			default:
			}

			sr.mu.Lock()
			hasStreams := len(sr.streams) > 0 && len(sr.streamInfos) > 0
			if hasStreams {
				client.streams = sr.streams
				sr.mu.Unlock()
				break
			}
			sr.mu.Unlock()

			if waited >= maxWait {
				waited = 0
			}
			time.Sleep(100 * time.Millisecond)
			waited++
		}

		// 从拉流端获取流信息生成SDP
		sr.mu.Lock()
		streamInfos := sr.streamInfos
		sr.mu.Unlock()

		if len(streamInfos) == 0 {
			client.Close()
			continue
		}

		// 生成SDP
		sdp := generateSDP(streamInfos)

		// 发送ANNOUNCE请求
		err = client.Announce([]byte(sdp))
		if err != nil {
			sr.mu.Lock()
			sr.pushStatus[pushIndex] = "ANNOUNCE失败"
			sr.mu.Unlock()
			client.Close()
			continue
		}

		// 为每个流发送SETUP请求
		for i := range client.streams {
			transport := fmt.Sprintf("RTP/AVP/TCP;interleaved=%d-%d", i*2, i*2+1)
			_, err = client.Setup(i, transport)
			if err != nil {
				sr.mu.Lock()
				sr.pushStatus[pushIndex] = fmt.Sprintf("SETUP失败(流%d)", i)
				sr.mu.Unlock()
				client.Close()
				continue
			}
		}

		// 发送RECORD请求开始推流
		err = client.Record()
		if err != nil {
			sr.mu.Lock()
			sr.pushStatus[pushIndex] = "RECORD失败"
			sr.mu.Unlock()
			client.Close()
			continue
		}

		// 重置重试计数
		atomic.StoreInt64(&sr.pushRetryCount[pushIndex], 0)

		// 保存推流客户端
		sr.mu.Lock()
		if pushIndex >= len(sr.pushClients) {
			// 扩展切片
			for len(sr.pushClients) <= pushIndex {
				sr.pushClients = append(sr.pushClients, nil)
			}
		}
		sr.pushClients[pushIndex] = client
		sr.pushStatus[pushIndex] = "推流中"
		sr.mu.Unlock()

		// 转发数据包
		for {
			select {
			case <-sr.ctx.Done():
				client.Close()
				return
			case pkt := <-packetChan:
				// 将Packet转换为RTP包并发送
				rtpTimestamp := uint32(pkt.Time.Nanoseconds() / 1000000 * 90) // 90kHz

				// 获取该流的payload type
				var payloadType byte = 96 // 默认
				sr.mu.Lock()
				if int(pkt.Idx) < len(sr.streamInfos) {
					payloadType = byte(sr.streamInfos[int(pkt.Idx)].payloadType)
				}
				sr.mu.Unlock()

				// 写入RTP包
				err := client.WriteRTP(int(pkt.Idx), pkt.Data, rtpTimestamp, payloadType)
				if err != nil {
					sr.mu.Lock()
					sr.pushStatus[pushIndex] = "写入失败"
					sr.pushClients[pushIndex] = nil
					sr.mu.Unlock()
					client.Close()
					// 触发重连
					go sr.pushStreamSingle(pushIndex)
					return
				}
				// 统计发送字节数
				atomic.AddInt64(&sr.pushBytes[pushIndex], int64(len(pkt.Data)))
			}
		}
	}
}

// Start 启动拉流和推流
func (sr *StreamRelay) Start() {
	// 启动拉流
	go sr.pullStream()
	// 启动所有推流地址
	for i := range sr.pushURLs {
		go sr.pushStreamSingle(i)
	}
}

// Stop 停止拉流和推流
func (sr *StreamRelay) Stop() {
	// 取消上下文，停止所有goroutine
	sr.cancel()
	// 关闭所有连接
	sr.mu.Lock()
	if sr.pullClient != nil {
		sr.pullClient.Close()
	}
	for _, client := range sr.pushClients {
		if client != nil {
			client.Close()
		}
	}
	sr.mu.Unlock()
}

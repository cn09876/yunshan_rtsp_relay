/*
 * 云杉推拉流 YsLiver - SDP处理
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"fmt"
	"strconv"
	"strings"
)

// StreamInfo 流信息结构体
type StreamInfo struct {
	codecType   string // 编解码类型："H264" 或 "H265"
	payloadType int    // RTP负载类型
	fmtp        string // fmtp参数（sprop-vps/sps/pps等）
	rtpmap      string // rtpmap信息
}

// parseSDP 解析SDP，提取编解码信息
func parseSDP(sdp []byte) ([]StreamInfo, error) {
	sdpStr := string(sdp)
	lines := strings.Split(sdpStr, "\r\n")

	var streamInfos []StreamInfo
	var currentMedia *StreamInfo

	// 逐行解析SDP
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// 解析 m=video 行，标识视频流
		if strings.HasPrefix(line, "m=video") {
			// 如果之前有流，先保存
			if currentMedia != nil {
				streamInfos = append(streamInfos, *currentMedia)
			}
			// 创建新的流信息
			currentMedia = &StreamInfo{}
			// 提取payload type（m=video 0 RTP/AVP 96）
			parts := strings.Fields(line)
			if len(parts) >= 4 {
				if pt, err := strconv.Atoi(parts[3]); err == nil {
					currentMedia.payloadType = pt
				}
			}
		}

		// 解析 a=rtpmap 行，获取编解码类型
		if strings.HasPrefix(line, "a=rtpmap:") {
			if currentMedia == nil {
				continue
			}
			// 保存完整的rtpmap行
			currentMedia.rtpmap = line
			// 判断编解码类型
			if strings.Contains(line, "H265") || strings.Contains(line, "HEVC") {
				currentMedia.codecType = "H265"
			} else if strings.Contains(line, "H264") || strings.Contains(line, "AVC") {
				currentMedia.codecType = "H264"
			}
		}

		// 解析 a=fmtp 行，获取格式参数
		if strings.HasPrefix(line, "a=fmtp:") {
			if currentMedia == nil {
				continue
			}
			// 提取fmtp参数（去掉 a=fmtp:96 前缀）
			if idx := strings.Index(line, " "); idx > 0 {
				currentMedia.fmtp = line[idx+1:]
			} else if idx := strings.Index(line, ":"); idx > 0 {
				parts := strings.SplitN(line, ":", 3)
				if len(parts) >= 3 {
					currentMedia.fmtp = parts[2]
				}
			}
		}
	}

	// 添加最后一个流
	if currentMedia != nil {
		streamInfos = append(streamInfos, *currentMedia)
	}

	// 检查是否找到视频流
	if len(streamInfos) == 0 {
		return nil, fmt.Errorf("未找到视频流")
	}

	return streamInfos, nil
}

// generateSDP 根据解析的流信息生成SDP
func generateSDP(streamInfos []StreamInfo) string {
	var sdp strings.Builder
	// SDP头部
	sdp.WriteString("v=0\r\n")
	sdp.WriteString("o=- 0 0 IN IP4 127.0.0.1\r\n")
	sdp.WriteString("s=Stream\r\n")
	sdp.WriteString("c=IN IP4 127.0.0.1\r\n")
	sdp.WriteString("t=0 0\r\n")

	// 为每个流生成媒体描述
	for i, info := range streamInfos {
		// 媒体行
		sdp.WriteString(fmt.Sprintf("m=video 0 RTP/AVP %d\r\n", info.payloadType))

		// 使用原始rtpmap或生成新的
		if info.rtpmap != "" {
			// rtpmap应该已经是完整格式（a=rtpmap:96 H264/90000），直接使用
			sdp.WriteString(fmt.Sprintf("%s\r\n", info.rtpmap))
		} else {
			// 如果没有rtpmap，根据编解码类型生成
			if info.codecType == "H265" {
				sdp.WriteString(fmt.Sprintf("a=rtpmap:%d H265/90000\r\n", info.payloadType))
			} else {
				sdp.WriteString(fmt.Sprintf("a=rtpmap:%d H264/90000\r\n", info.payloadType))
			}
		}

		// 添加fmtp参数
		if info.fmtp != "" {
			sdp.WriteString(fmt.Sprintf("a=fmtp:%d %s\r\n", info.payloadType, info.fmtp))
		} else if info.codecType == "H265" {
			// H265默认fmtp
			sdp.WriteString(fmt.Sprintf("a=fmtp:%d sprop-vps=QAEMAf//AWAAAAMAAAMAAAMAAAMAlqwJ; sprop-sps=QgEBAWAAAAMAAAMAAAMAAAMAlqABQCAFof4qtO6JLuaAgAg9YADN/mAE; sprop-pps=RAHAcvAbJA==\r\n", info.payloadType))
		} else if info.codecType == "H264" {
			// H264默认fmtp
			sdp.WriteString(fmt.Sprintf("a=fmtp:%d packetization-mode=1\r\n", info.payloadType))
		}

		// 控制行
		sdp.WriteString(fmt.Sprintf("a=control:trackID=%d\r\n", i))
	}

	return sdp.String()
}

/*
 * 云杉推拉流 YsLiver - RTSP客户端
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// RTSPPullClient RTSP拉流客户端
type RTSPPullClient struct {
	conn    net.Conn      // TCP连接
	brconn  *bufio.Reader // 缓冲读取器
	url     *url.URL      // RTSP URL
	cseq    uint          // 请求序列号
	session string        // Session ID
}

// RTSPPushClient RTSP推流客户端
type RTSPPushClient struct {
	conn        net.Conn      // TCP连接
	brconn      *bufio.Reader // 缓冲读取器
	url         *url.URL      // RTSP URL
	cseq        uint          // 请求序列号
	session     string        // Session ID
	streams     []CodecData   // 流信息
	sequenceNum []uint16      // 每个流的RTP序列号
}

// NewRTSPPullClient 创建RTSP拉流客户端
func NewRTSPPullClient(uri string) (*RTSPPullClient, error) {
	// 解析URL
	u, err := url.Parse(uri)
	if err != nil {
		return nil, err
	}

	// 如果URL中没有端口，默认使用554
	if _, _, err := net.SplitHostPort(u.Host); err != nil {
		u.Host = u.Host + ":554"
	}

	// 建立TCP连接，超时10秒
	conn, err := net.DialTimeout("tcp", u.Host, 10*time.Second)
	if err != nil {
		return nil, err
	}

	return &RTSPPullClient{
		conn:   conn,
		brconn: bufio.NewReader(conn),
		url:    u,
	}, nil
}

// writeRequest 写入RTSP请求
func (pc *RTSPPullClient) writeRequest(method, uri string, headers []string) error {
	pc.cseq++ // 递增序列号
	buf := &bytes.Buffer{}
	// 写入请求行
	fmt.Fprintf(buf, "%s %s RTSP/1.0\r\n", method, uri)
	fmt.Fprintf(buf, "CSeq: %d\r\n", pc.cseq)
	fmt.Fprintf(buf, "User-Agent: rtsp-relay/1.0\r\n")
	// 如果有session，添加到请求头
	if pc.session != "" {
		fmt.Fprintf(buf, "Session: %s\r\n", pc.session)
	}
	// 添加其他请求头
	for _, h := range headers {
		fmt.Fprintf(buf, "%s\r\n", h)
	}
	fmt.Fprintf(buf, "\r\n")

	// 设置写入超时
	pc.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	defer pc.conn.SetWriteDeadline(time.Time{})

	// 发送请求
	_, err := pc.conn.Write(buf.Bytes())
	return err
}

// readResponse 读取RTSP响应
func (pc *RTSPPullClient) readResponse() (int, textproto.MIMEHeader, []byte, error) {
	var statusCode int
	var headers textproto.MIMEHeader
	var body []byte

	// 设置读取超时
	pc.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	defer pc.conn.SetReadDeadline(time.Time{})

	// 读取状态行
	line, err := pc.brconn.ReadString('\n')
	if err != nil {
		return 0, nil, nil, err
	}

	// 解析状态码
	parts := strings.Split(strings.TrimSpace(line), " ")
	if len(parts) >= 2 {
		statusCode, _ = strconv.Atoi(parts[1])
	}

	// 读取响应头
	headers, err = textproto.NewReader(pc.brconn).ReadMIMEHeader()
	if err != nil {
		return 0, nil, nil, err
	}

	// 提取Session ID
	if session := headers.Get("Session"); session != "" {
		if parts := strings.Split(session, ";"); len(parts) > 0 {
			pc.session = strings.TrimSpace(parts[0])
		}
	}

	// 读取响应体（如果有）
	contentLength := 0
	if cl := headers.Get("Content-Length"); cl != "" {
		contentLength, _ = strconv.Atoi(cl)
	}

	if contentLength > 0 {
		body = make([]byte, contentLength)
		io.ReadFull(pc.brconn, body)
	}

	return statusCode, headers, body, nil
}

// Describe 发送DESCRIBE请求获取SDP
func (pc *RTSPPullClient) Describe() ([]byte, error) {
	// 发送DESCRIBE请求
	err := pc.writeRequest("DESCRIBE", pc.url.String(), []string{"Accept: application/sdp"})
	if err != nil {
		return nil, err
	}

	// 读取响应
	statusCode, _, body, err := pc.readResponse()
	if err != nil {
		return nil, err
	}

	// 检查状态码
	if statusCode != 200 {
		return nil, fmt.Errorf("DESCRIBE failed with status %d", statusCode)
	}

	return body, nil
}

// Setup 发送SETUP请求建立传输通道
func (pc *RTSPPullClient) Setup(streamIndex int) error {
	// 使用TCP interleaved模式
	transport := fmt.Sprintf("RTP/AVP/TCP;unicast;interleaved=%d-%d", streamIndex*2, streamIndex*2+1)
	// 根据SDP中的control字段确定URI，简化处理使用streamid格式
	uri := fmt.Sprintf("%s/streamid=%d", pc.url.String(), streamIndex)

	// 发送SETUP请求
	err := pc.writeRequest("SETUP", uri, []string{fmt.Sprintf("Transport: %s", transport)})
	if err != nil {
		return err
	}

	// 读取响应
	statusCode, _, body, err := pc.readResponse()
	if err != nil {
		return err
	}

	// 检查状态码
	if statusCode != 200 {
		return fmt.Errorf("SETUP failed with status %d, body: %s", statusCode, string(body))
	}

	return nil
}

// Play 发送PLAY请求开始播放
func (pc *RTSPPullClient) Play() error {
	// 发送PLAY请求
	err := pc.writeRequest("PLAY", pc.url.String(), []string{"Range: npt=0.000-"})
	if err != nil {
		return err
	}

	// 读取响应
	statusCode, _, _, err := pc.readResponse()
	if err != nil {
		return err
	}

	// 检查状态码
	if statusCode != 200 {
		return fmt.Errorf("PLAY failed with status %d", statusCode)
	}

	return nil
}

// Close 关闭连接
func (pc *RTSPPullClient) Close() {
	if pc.conn != nil {
		pc.conn.Close()
	}
}

// NewRTSPPushClient 创建RTSP推流客户端
func NewRTSPPushClient(uri string) (*RTSPPushClient, error) {
	// 解析URL
	u, err := url.Parse(uri)
	if err != nil {
		return nil, err
	}

	// 如果URL中没有端口，默认使用554
	if _, _, err := net.SplitHostPort(u.Host); err != nil {
		u.Host = u.Host + ":554"
	}

	// 建立TCP连接，超时10秒
	conn, err := net.DialTimeout("tcp", u.Host, 10*time.Second)
	if err != nil {
		return nil, err
	}

	client := &RTSPPushClient{
		conn:        conn,
		brconn:      bufio.NewReader(conn),
		url:         u,
		sequenceNum: make([]uint16, 2), // 支持最多2个流
	}

	return client, nil
}

// writeRequest 写入RTSP请求（推流端）
func (pc *RTSPPushClient) writeRequest(method, uri string, headers []string, body []byte) error {
	pc.cseq++ // 递增序列号
	buf := &bytes.Buffer{}
	// 写入请求行
	fmt.Fprintf(buf, "%s %s RTSP/1.0\r\n", method, uri)
	fmt.Fprintf(buf, "CSeq: %d\r\n", pc.cseq)
	fmt.Fprintf(buf, "User-Agent: rtsp-relay/1.0\r\n")
	// 如果有session，添加到请求头
	if pc.session != "" {
		fmt.Fprintf(buf, "Session: %s\r\n", pc.session)
	}
	// 添加其他请求头
	for _, h := range headers {
		fmt.Fprintf(buf, "%s\r\n", h)
	}
	fmt.Fprintf(buf, "\r\n")
	// 如果有请求体，添加到请求中
	if body != nil {
		buf.Write(body)
	}

	// 设置写入超时
	pc.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	defer pc.conn.SetWriteDeadline(time.Time{})

	// 发送请求
	_, err := pc.conn.Write(buf.Bytes())
	return err
}

// readResponse 读取RTSP响应（推流端）
func (pc *RTSPPushClient) readResponse() (int, textproto.MIMEHeader, []byte, error) {
	var statusCode int
	var headers textproto.MIMEHeader
	var body []byte

	// 设置读取超时
	pc.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	defer pc.conn.SetReadDeadline(time.Time{})

	// 读取状态行
	line, err := pc.brconn.ReadString('\n')
	if err != nil {
		return 0, nil, nil, fmt.Errorf("读取响应行失败: %v", err)
	}

	// 解析状态码
	parts := strings.Split(strings.TrimSpace(line), " ")
	if len(parts) >= 2 {
		statusCode, _ = strconv.Atoi(parts[1])
	}

	// 读取响应头
	headers, err = textproto.NewReader(pc.brconn).ReadMIMEHeader()
	if err != nil {
		return 0, nil, nil, fmt.Errorf("读取响应头失败: %v", err)
	}

	// 提取Session ID
	if session := headers.Get("Session"); session != "" {
		if parts := strings.Split(session, ";"); len(parts) > 0 {
			pc.session = strings.TrimSpace(parts[0])
		}
	}

	// 读取响应体（如果有）
	contentLength := 0
	if cl := headers.Get("Content-Length"); cl != "" {
		contentLength, _ = strconv.Atoi(cl)
	}

	if contentLength > 0 {
		body = make([]byte, contentLength)
		if _, err := io.ReadFull(pc.brconn, body); err != nil {
			return 0, nil, nil, fmt.Errorf("读取响应体失败: %v", err)
		}
	}

	return statusCode, headers, body, nil
}

// Announce 发送ANNOUNCE请求，告知服务器SDP信息
func (pc *RTSPPushClient) Announce(sdp []byte) error {
	headers := []string{
		"Content-Type: application/sdp",
		fmt.Sprintf("Content-Length: %d", len(sdp)),
	}

	// 使用完整URL
	announceURI := pc.url.String()
	err := pc.writeRequest("ANNOUNCE", announceURI, headers, sdp)
	if err != nil {
		return fmt.Errorf("写入ANNOUNCE请求失败: %v", err)
	}

	// 读取响应
	statusCode, _, body, err := pc.readResponse()
	if err != nil {
		return fmt.Errorf("读取ANNOUNCE响应失败: %v", err)
	}

	// 检查状态码
	if statusCode != 200 {
		return fmt.Errorf("ANNOUNCE failed with status %d, body: %s", statusCode, string(body))
	}

	return nil
}

// Setup 发送SETUP请求建立传输通道（推流端）
func (pc *RTSPPushClient) Setup(streamIndex int, transport string) (string, error) {
	// ZLM使用trackID参数，格式为 /live/lp26/trackID=0
	uri := fmt.Sprintf("%s/trackID=%d", pc.url.RequestURI(), streamIndex)
	headers := []string{
		fmt.Sprintf("Transport: %s", transport),
	}
	// 发送SETUP请求
	err := pc.writeRequest("SETUP", uri, headers, nil)
	if err != nil {
		return "", fmt.Errorf("发送SETUP请求失败: %v", err)
	}

	// 读取响应
	statusCode, respHeaders, _, err := pc.readResponse()
	if err != nil {
		return "", fmt.Errorf("读取SETUP响应失败: %v", err)
	}

	// 检查状态码
	if statusCode != 200 {
		return "", fmt.Errorf("SETUP failed with status %d", statusCode)
	}

	// 提取Transport头中的信息
	transportHeader := respHeaders.Get("Transport")
	if transportHeader == "" {
		return "", fmt.Errorf("no Transport header in response")
	}

	return transportHeader, nil
}

// Record 发送RECORD请求开始推流
func (pc *RTSPPushClient) Record() error {
	// 发送RECORD请求
	err := pc.writeRequest("RECORD", pc.url.RequestURI(), []string{"Range: npt=0.000-"}, nil)
	if err != nil {
		return err
	}

	// 读取响应
	statusCode, _, _, err := pc.readResponse()
	if err != nil {
		return err
	}

	// 检查状态码
	if statusCode != 200 {
		return fmt.Errorf("RECORD failed with status %d", statusCode)
	}

	return nil
}

// createRTPPacket 创建RTP数据包
func (pc *RTSPPushClient) createRTPPacket(streamIndex int, payload []byte, timestamp uint32, payloadType byte) []byte {
	// RTP头：12字节
	rtpHeader := make([]byte, 12)
	rtpHeader[0] = 0x80               // V=2, P=0, X=0, CC=0
	rtpHeader[1] = payloadType & 0x7F // PT, M=0

	// 序列号（递增）
	if streamIndex < len(pc.sequenceNum) {
		pc.sequenceNum[streamIndex]++
		binary.BigEndian.PutUint16(rtpHeader[2:4], pc.sequenceNum[streamIndex])
	}

	// 时间戳
	binary.BigEndian.PutUint32(rtpHeader[4:8], timestamp)
	// SSRC (简化，使用固定值)
	binary.BigEndian.PutUint32(rtpHeader[8:12], 0x12345678)

	// 组合RTP头和负载
	rtpPacket := append(rtpHeader, payload...)
	return rtpPacket
}

// WriteRTP 写入RTP数据包（TCP interleaved模式）
func (pc *RTSPPushClient) WriteRTP(streamIndex int, payload []byte, timestamp uint32, payloadType byte) error {
	// 创建RTP包
	rtpPacket := pc.createRTPPacket(streamIndex, payload, timestamp, payloadType)

	// TCP interleaved模式：$ + channel + length + RTP packet
	channel := streamIndex * 2
	interleavedPacket := make([]byte, 4+len(rtpPacket))
	interleavedPacket[0] = '$'                                                 // 标识符
	interleavedPacket[1] = byte(channel)                                       // 通道号
	binary.BigEndian.PutUint16(interleavedPacket[2:4], uint16(len(rtpPacket))) // 长度
	copy(interleavedPacket[4:], rtpPacket)                                     // RTP数据

	// 发送数据
	_, err := pc.conn.Write(interleavedPacket)
	return err
}

// Close 关闭连接
func (pc *RTSPPushClient) Close() {
	if pc.conn != nil {
		pc.conn.Close()
	}
}

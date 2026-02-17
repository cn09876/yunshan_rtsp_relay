/*
 * 云杉推拉流 YsLiver - 数据类型定义
 * 公司: 云杉数据
 * 开发者: 谷雨
 * 日期: 2025-02-17
 */

package main

import "time"

// Packet 数据包结构体（替代joy4的av.Packet）
type Packet struct {
	Idx  int8          // 流索引
	Data []byte        // 数据负载
	Time time.Duration // 时间戳
}

// CodecData 编解码数据结构体（替代joy4的av.CodecData）
type CodecData struct {
	CodecType int // 编解码类型：0=H264, 1=H265
}

// 编解码类型常量
const (
	CodecH264 = 0
	CodecH265 = 1
)

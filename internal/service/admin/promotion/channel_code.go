package promotion

import (
	"fmt"
	"sync"

	"github.com/sqids/sqids-go"
)

// 业务员编码 sqids 方案：编码业务员主键 id，天然唯一、无需查重重试。
// channelCodeAlphabet 字母表：库默认字母表含大写字母，这里显式限定为小写字母 + 数字，
// 避免链接/口述场景大小写混排易错；
// channelCodeMinLength 编码最小长度：sqids 的 MinLength 是下限（不足时自动补齐），不是截断上限。
// 36 位字母表下，主键 id < 35^3≈42875 时输出恰为 4 位，超出后随 id 增长自然变长（sqids 编码任意整数的固有行为）
const (
	channelCodeAlphabet  = "abcdefghijklmnopqrstuvwxyz0123456789"
	channelCodeMinLength = 4
)

var (
	channelSqidsOnce sync.Once
	channelSqidsIns  *sqids.Sqids
)

// channelSqids 懒初始化 sqids 编码器（小写字母 + 数字字母表），进程内单例复用
func channelSqids() *sqids.Sqids {
	channelSqidsOnce.Do(func() {
		encoder, err := sqids.New(sqids.Options{
			Alphabet:  channelCodeAlphabet,
			MinLength: channelCodeMinLength,
		})
		if err != nil {
			// 字母表合法，此处不可能失败；失败属编码方案配置错误，直接崩溃暴露问题
			panic(fmt.Sprintf("初始化业务员编码 sqids 失败: %v", err))
		}
		channelSqidsIns = encoder
	})
	return channelSqidsIns
}

// encodeChannelCode 按 sqids 方案将业务员主键 id 编码为最小 4 位的业务员编码
func encodeChannelCode(id uint) (string, error) {
	code, err := channelSqids().Encode([]uint64{uint64(id)})
	if err != nil {
		return "", fmt.Errorf("generate promoter code failed: %w", err)
	}
	return code, nil
}

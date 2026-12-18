// Package transport 定义接入通道契约（WS / Webhook / 自定义）。
package transport

import (
	"context"
	"errors"

	"github.com/kissqianfu/QQ-SDK/core/event"
)

// ErrClosed 表示接入通道已关闭：emit 在收尾阶段返回它，transport 应停止而不是继续投递。
var ErrClosed = errors.New("transport: 通道已关闭")

// ErrTerminalClose 表示内置 WebSocket 通道以不可恢复关闭码断开（Run 直接返回，宿主应告警或退出）。
var ErrTerminalClose = errors.New("transport: 网关关闭码不可恢复，停止重连")

// Session 是可持久化的 WebSocket 会话状态（用于断线 Resume）。
type Session struct {
	SessionID string
	Seq       int64
}

// SessionStore 持久化 WebSocket 会话与 seq；由业务实现并注入以支持跨重启 Resume。
type SessionStore interface {
	Load(ctx context.Context) (Session, bool, error)
	Save(ctx context.Context, s Session) error
	Clear(ctx context.Context) error
}

// Shard 是分片信息；单机器人固定 {0,1}，保留字段仅为协议完整。
type Shard struct {
	Index int
	Count int
}

// Transport 是一条接入通道。SDK 不替业务起 server，也不抢端口。
type Transport interface {
	// Run 阻塞运行；收到事件调 emit；返回 nil 表示 ctx 取消。
	Run(ctx context.Context, emit func(*event.Event) error) error
	// Name 返回通道名（"websocket" | "webhook"）。
	Name() string
}

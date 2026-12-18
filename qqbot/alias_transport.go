package qqbot

// alias_transport.go 是通道契约、token 存储、错误值与协议常量的门面别名。

import (
	"github.com/kissqianfu/QQ-SDK/core/apierr"
	"github.com/kissqianfu/QQ-SDK/core/token"
	"github.com/kissqianfu/QQ-SDK/core/transport"
	"github.com/kissqianfu/QQ-SDK/internal/transport/webhook"
	"github.com/kissqianfu/QQ-SDK/internal/transport/ws"
)

// 通道契约：自定义 Transport 与 WS SessionStore 注入时使用。
type (
	Transport    = transport.Transport
	Shard        = transport.Shard
	Session      = transport.Session
	SessionStore = transport.SessionStore
)

var (
	// ErrClosed 表示接入通道已关闭（emit 在收尾阶段返回它，transport 应停止）。
	ErrClosed = transport.ErrClosed
	// ErrTerminalClose 表示内置 WebSocket 以不可恢复关闭码断开（Run 直接返回，宿主应告警或退出）。
	ErrTerminalClose = transport.ErrTerminalClose
)

// token 存取契约与默认内存实现。
type (
	TokenStore   = token.Store
	TokenMemory  = token.Memory
	TokenDeleter = token.Deleter
)

// NewTokenMemory 创建默认内存 token 存储。
func NewTokenMemory() *TokenMemory { return token.NewMemory() }

// ThrottleError 是本地主动配额拒绝的详细错误；ErrThrottledLocal 用于 errors.Is 判定。
type ThrottleError = apierr.ThrottleError

var ErrThrottledLocal = apierr.ErrThrottledLocal

// 内置 Webhook 验签请求头名（自建验签逻辑时可复用）。
const (
	SignatureHeader = webhook.SignatureHeader
	TimestampHeader = webhook.TimestampHeader
	AppIDHeader     = webhook.AppIDHeader
)

// DefaultGatewayEndpoint 是内置 WebSocket 获取 wss 地址的默认端点。
const DefaultGatewayEndpoint = ws.DefaultGatewayEndpoint

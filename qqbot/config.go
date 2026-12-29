package qqbot

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kissqianfu/QQ-SDK/core/api"
	"github.com/kissqianfu/QQ-SDK/core/transport"
)

// Config 是 SDK 通用配置（与接入通道无关）。
// 构造函数三选一：
//   - New(cfg)：纯 REST（仅用 Sender），或由 cfg.Transport 提供自定义接入通道；
//   - NewWS(cfg, WSConfig{})：内置 WebSocket 通道；
//   - NewWebhook(cfg, WebhookConfig{})：内置 Webhook 回调通道。
type Config struct {
	AppID     string
	AppSecret string

	// HTTP 为 nil 时 REST 与内置通道各自按默认配置新建 client（不共享）；非 nil 时 REST 与内置通道共用。
	HTTP   *http.Client
	Tokens TokenStore   // nil = 内存实现
	Logger *slog.Logger // nil = 静默

	// BaseURL / TokenURL 覆盖 REST 与 token 端点（沙箱/测试用）；空 = 官方正式地址。
	BaseURL  string
	TokenURL string

	// Transport 是自定义接入通道，仅 New() 使用；NewWS/NewWebhook 时必须为空。
	Transport transport.Transport

	// Quota 是出站主动消息三层配额；nil 用默认口径，QuotaConfig.Disable 可整体关闭。
	Quota *QuotaConfig

	// RetryNonIdempotent 为 true 时非幂等请求（POST）遇到可重试服务端错误（5xx）也重试（默认不重试）。
	RetryNonIdempotent bool

	// Retry 控制 REST 重试；nil = 默认（3 次尝试 / 100ms 基退避 / Retry-After 上限 30s）。
	Retry *RetryConfig

	// MaxContentLen 是文本/Markdown 正文上限（rune 计；0 = 不校验）。
	MaxContentLen int
}

// WSConfig 是内置 WebSocket 通道选项；AppID / Token / HTTP / Logger 由 Config 统一提供。
type WSConfig struct {
	Intents uint32
	Shard   Shard

	// SessionStore 持久化会话与 seq；nil = 进程内内存（跨重启走重新 Identify）。
	SessionStore SessionStore

	// GatewayURL 非空时直接拨号（忽略 GatewayEndpoint / GatewayBot）；为空时先 GET GatewayEndpoint 换取 wss 地址。
	GatewayURL      string
	GatewayEndpoint string
	// GatewayBot 为 true 时改用 GET /gateway/bot（可拿分片建议与 session 限额）。
	GatewayBot bool

	// Dialer 覆盖 WebSocket 拨号器（代理/自定义 TLS）；nil = websocket.DefaultDialer。
	Dialer *websocket.Dialer

	// HeartbeatInterval ≤0 时用 Hello 下发的值。
	HeartbeatInterval time.Duration
	// StaleTimeout 是读空闲判死阈值；≤0 = 默认 2×心跳间隔。
	StaleTimeout time.Duration

	// Dedupe 是事件幂等钩子：返回 false 表示重复事件，直接跳过。
	Dedupe func(ctx context.Context, eventID string) (bool, error)
}

// WebhookEventMeta 是 Webhook 去重与丢弃回调所需的信封元数据（ID 用最外层 id）。
type WebhookEventMeta struct {
	ID   string
	Type string
	Raw  []byte
}

// WebhookConfig 是内置 Webhook 通道选项；Secret / AppID / Logger 由 Config 提供，OnEvent 由门面接管（事件经 Events() 输出）。
type WebhookConfig struct {
	// Window 是时间戳校验窗口（≤0 = 默认）。MaxBody 是请求体上限（≤0 = 默认）。
	Window  time.Duration
	MaxBody int64

	// QueueSize / Workers 是异步派发队列容量与消费并发（≤0 = 默认 256 / 32）。
	QueueSize int
	Workers   int

	// Deduper 可选：返回 false 表示重复（只 ACK、不回调）。
	Deduper func(ctx context.Context, meta WebhookEventMeta) (bool, error)
	// OnDrop 可选：事件被丢弃时回调（在 HTTP 请求 goroutine 上执行，必须快速返回）。
	OnDrop func(meta WebhookEventMeta)
	// OnEventTimeout 是单条事件处理超时（≤0 = 默认 30s）。
	OnEventTimeout time.Duration
}

// Validate 校验必填项与配置合法性；New / NewWS / NewWebhook 装配 REST 客户端时都会调用。
func (c *Config) Validate() error {
	var errs []string
	add := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }

	if strings.TrimSpace(c.AppID) == "" {
		add("AppID 不能为空")
	}
	if strings.TrimSpace(c.AppSecret) == "" {
		add("AppSecret 不能为空")
	}
	if c.MaxContentLen < 0 {
		add("MaxContentLen 不能为负数（0 = 不校验）")
	}
	if c.Retry != nil {
		if c.Retry.Base < 0 {
			add("Retry.Base 不能为负数")
		}
		if c.Retry.MaxRetryAfter < 0 {
			add("Retry.MaxRetryAfter 不能为负数")
		}
	}
	for name, raw := range map[string]string{"BaseURL": c.BaseURL, "TokenURL": c.TokenURL} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			// 这里是用户配置的 API 域名，允许 http 以兼容本地测试端点；非 http(s) 直接拒绝。
			add("%s 必须是 http/https 绝对地址（当前 %q）", name, raw)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("qqbot: invalid config: %s", strings.Join(errs, "; "))
	}
	return nil
}

// QuotaConfig / RetryConfig 是 api 配置类型的门面别名（与 Config 字段对应，省一次 import）。
type (
	QuotaConfig = api.QuotaConfig
	RetryConfig = api.RetryConfig
)

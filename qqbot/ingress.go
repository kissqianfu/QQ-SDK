package qqbot

// ingress.go 是内置接入通道（ws / webhook）的装配与事件出口。
// 事件只从 Events() 出；收尾顺序固定：关 stop → 关 webhook handler → 关 done/events。

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/kissqianfu/QQ-SDK/core/api"
	"github.com/kissqianfu/QQ-SDK/core/event"
	"github.com/kissqianfu/QQ-SDK/core/transport"
	"github.com/kissqianfu/QQ-SDK/internal/transport/webhook"
	"github.com/kissqianfu/QQ-SDK/internal/transport/ws"
)

// loggerOrDiscard 落实「Config.Logger == nil = 静默」的约定。
func loggerOrDiscard(l *slog.Logger) *slog.Logger {
	if l != nil {
		return l
	}
	return slog.New(slog.DiscardHandler)
}

// newWSTransport 把 Config + WSConfig 映射为内部 ws.Options：
// AppID / Token / HTTP / Logger 统一由门面回填（Token 复用 REST 缓存与 401 换票）。
func newWSTransport(cfg Config, opts WSConfig, apiClient *api.Client) (transport.Transport, error) {
	wsOpts := ws.Options{
		AppID:             cfg.AppID,
		Token:             apiClient.Token,
		Intents:           opts.Intents,
		Shard:             opts.Shard,
		SessionStore:      opts.SessionStore,
		Logger:            loggerOrDiscard(cfg.Logger),
		GatewayURL:        opts.GatewayURL,
		GatewayEndpoint:   opts.GatewayEndpoint,
		GatewayBot:        opts.GatewayBot,
		Dialer:            opts.Dialer,
		HTTP:              cfg.HTTP, // 代理/自定义 CA 与 REST 共用
		HeartbeatInterval: opts.HeartbeatInterval,
		StaleTimeout:      opts.StaleTimeout,
		Dedupe:            opts.Dedupe,
	}
	if wsOpts.SessionStore == nil {
		// 未注入时使用内存 SessionStore；断线窗口内的事件仅靠 Resume 补发。
		wsOpts.SessionStore = ws.NewMemorySession()
	}
	tr, err := ws.New(wsOpts)
	if err != nil {
		return nil, fmt.Errorf("qqbot: 构造 ws 通道: %w", err)
	}
	return tr, nil
}

// newWebhookHandler 把 Config + WebhookConfig 映射为内部 webhook.Options：
// Secret / AppID / Logger 由门面回填，OnEvent 由门面独占。
func newWebhookHandler(cfg Config, opts WebhookConfig, onEvent func(context.Context, *event.Event)) (*webhook.Handler, error) {
	whOpts := webhook.Options{
		Secret:         cfg.AppSecret,
		AppID:          cfg.AppID,
		Window:         opts.Window,
		MaxBody:        opts.MaxBody,
		Logger:         loggerOrDiscard(cfg.Logger),
		QueueSize:      opts.QueueSize,
		Workers:        opts.Workers,
		OnEventTimeout: opts.OnEventTimeout,
		OnEvent:        onEvent,
	}
	if d := opts.Deduper; d != nil {
		whOpts.Deduper = func(ctx context.Context, meta webhook.EventMeta) (bool, error) {
			return d(ctx, WebhookEventMeta{ID: meta.ID, Type: meta.Type, Raw: meta.Raw})
		}
	}
	if od := opts.OnDrop; od != nil {
		whOpts.OnDrop = func(meta webhook.EventMeta) {
			od(WebhookEventMeta{ID: meta.ID, Type: meta.Type, Raw: meta.Raw})
		}
	}
	h, err := webhook.New(whOpts)
	if err != nil {
		return nil, fmt.Errorf("qqbot: 构造 webhook 通道: %w", err)
	}
	return h, nil
}

// WebhookHandler 是内置 Webhook 通道的回调处理器：标准 http.Handler 加监控与关闭。
type WebhookHandler interface {
	http.Handler
	// Acknowledged 返回已 ACK 次数。
	Acknowledged() int64
	// Dropped 返回所有原因（关闭期/队列满/解析失败）累计丢弃的事件数。
	Dropped() int64
	// DroppedByType 返回按事件类型统计的丢弃数。
	DroppedByType() map[string]int64
	// PublicKey 返回验签公钥（自检/测试用）。
	PublicKey() ed25519.PublicKey
	// Close 幂等关闭：停止接收新事件并等待已入队事件处理完。
	Close()
}

// WebhookHTTPHandler 返回 webhook 回调处理器，业务挂到自己的路由（如 /callback）。
// 非 webhook 模式返回 nil；应在启动 HTTP server 之前调用。
func (c *Client) WebhookHTTPHandler() WebhookHandler {
	if c.wh == nil {
		return nil
	}
	return c.wh
}

// onWebhookEvent 是门面独占的 OnEvent：stop 优先判定，ctx 由 OnEventTimeout 控制。
func (c *Client) onWebhookEvent(ctx context.Context, ev *event.Event) {
	// stop 优先判定：Close 后残留事件直接放弃。
	select {
	case <-c.stop:
		return
	default:
	}
	// 投递失败意味着事件被静默丢弃（Events 满或已收尾），必须告警；Logger==nil 按约定静默。
	if !c.deliver(ev, ctx.Done()) && c.cfg.Logger != nil {
		c.cfg.Logger.Warn("qqbot webhook 事件投递失败（已丢弃）",
			"event_id", ev.ID, "type", ev.Type)
	}
}

// deliver 把事件投递到 Events()。cancel 非 nil 时它关闭就放弃（ws 的 runCtx）；
// nil 在 select 中永久阻塞 = 不监听，于是 webhook/ws 两种模式共用同一段投递逻辑。
// 返回 false 表示没投进去，由调用方决定如何报告。
func (c *Client) deliver(ev *event.Event, cancel <-chan struct{}) bool {
	// 读锁 + eventsClosed：finalize 关 events 前先拿写锁，避免 send on closed。
	// 这里的阻塞发送形成反压。
	c.evMu.RLock()
	defer c.evMu.RUnlock()
	if c.eventsClosed {
		return false
	}
	select {
	case c.events <- ev:
		return true
	case <-cancel:
		return false
	case <-c.stop:
		return false
	}
}

// runWebhook 是 webhook 模式的 Run：只等取消，收尾统一在 finalize 里做（先关 stop 再关 handler，避免死锁）。
func (c *Client) runWebhook(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

// finalize 是两种模式共用的收尾：只执行一次，顺序不可调换。
func (c *Client) finalize() {
	c.stopOnce.Do(func() { close(c.stop) })
	if c.wh != nil {
		c.wh.Close() // 停收（新请求 503，平台重推）→ 等已入队事件处理完（此时 stop 已关，worker 能退出）
	}
	c.closeOnce.Do(func() {
		// 先关 events 再关 done：Close 等到 done 返回时，events 一定已经关闭。
		c.evMu.Lock()
		c.eventsClosed = true
		close(c.events)
		c.evMu.Unlock()
		close(c.done)
	})
}

// wsEmit 是 ws 模式的事件出口，ctx 取消时返回错误以停止 transport。
func (c *Client) wsEmit(ctx context.Context) func(*event.Event) error {
	return func(ev *event.Event) error {
		if c.deliver(ev, ctx.Done()) {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return transport.ErrClosed
	}
}

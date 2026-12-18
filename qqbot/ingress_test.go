package qqbot

// ingress_test.go 覆盖门面双通道装配：
// 构造器校验、WS 装配、Webhook 回调投递、去重钩子、满载关闭不死锁。

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestNewWSBuildsTransport(t *testing.T) {
	customIntents := IntentGroupAndC2CEvent | IntentInteraction
	c, err := NewWS(Config{AppID: "app", AppSecret: "secret"}, WSConfig{Intents: customIntents})
	if err != nil {
		t.Fatalf("NewWS() error = %v", err)
	}
	if c.tr == nil || c.tr.Name() != "websocket" {
		t.Fatalf("NewWS 未装配 transport: %+v", c.tr)
	}
	if c.WebhookHTTPHandler() != nil {
		t.Fatal("WS 模式不应有 webhook handler")
	}
}

func TestNewWSRejectsCustomTransport(t *testing.T) {
	_, err := NewWS(Config{AppID: "app", AppSecret: "secret", Transport: &fakeTransport{}}, WSConfig{})
	if err == nil {
		t.Fatal("NewWS(带 Config.Transport) error = nil, want error")
	}
}

func TestNewWebhookRejectsCustomTransport(t *testing.T) {
	_, err := NewWebhook(Config{AppID: "app", AppSecret: "secret", Transport: &fakeTransport{}}, WebhookConfig{})
	if err == nil {
		t.Fatal("NewWebhook(带 Config.Transport) error = nil, want error")
	}
}

func TestWebhookHTTPHandlerNilWithoutWebhook(t *testing.T) {
	c, err := New(Config{AppID: "app", AppSecret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if c.WebhookHTTPHandler() != nil {
		t.Fatal("非 webhook 构造时 WebhookHTTPHandler 应为 nil")
	}
}

// signedWebhookRequest 造一条带合法签名的 op0 回调请求（与 webhook 包内部算法一致）。
func signedWebhookRequest(t *testing.T, secret string, body []byte) *http.Request {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = secret[i%len(secret)]
	}
	key := ed25519.NewKeyFromSeed(seed)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := ed25519.Sign(key, append([]byte(ts), body...))
	req := httptest.NewRequest(http.MethodPost, "/callback", bytes.NewReader(body))
	req.Header.Set(SignatureHeader, hex.EncodeToString(sig))
	req.Header.Set(TimestampHeader, ts)
	// 门面配置了 AppID 后，缺失该头一律 401（防"省略头"绕过校验）。
	req.Header.Set(AppIDHeader, "app")
	return req
}

func TestNewWebhookDeliversEvents(t *testing.T) {
	secret := "test-secret"
	c, err := NewWebhook(Config{AppID: "app", AppSecret: secret}, WebhookConfig{})
	if err != nil {
		t.Fatalf("NewWebhook() error = %v", err)
	}
	h := c.WebhookHTTPHandler()
	if h == nil {
		t.Fatal("webhook 模式 WebhookHTTPHandler() = nil")
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- c.Run(ctx) }()

	body := []byte(`{"id":"EV-1","op":0,"t":"FRIEND_ADD","d":{"openid":"u1"}}`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, signedWebhookRequest(t, secret, body))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook status = %d", rec.Code)
	}

	select {
	case ev := <-c.Events():
		if ev.ID != "EV-1" {
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("事件未从 Events() 出来")
	}

	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run 未在取消后返回")
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

// TestWebhookConfigDeduperReceivesMeta 验证 WebhookConfig.Deduper 收到门面定义的 meta 且重复事件被丢弃。
func TestWebhookConfigDeduperReceivesMeta(t *testing.T) {
	secret := "test-secret"
	metas := make(chan WebhookEventMeta, 4)
	c, err := NewWebhook(Config{AppID: "app", AppSecret: secret}, WebhookConfig{
		Deduper: func(ctx context.Context, meta WebhookEventMeta) (bool, error) {
			metas <- meta
			return meta.ID != "EV-DUP", nil
		},
	})
	if err != nil {
		t.Fatalf("NewWebhook() error = %v", err)
	}
	h := c.WebhookHTTPHandler()
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- c.Run(ctx) }()

	body := []byte(`{"id":"EV-OK","op":0,"t":"FRIEND_ADD","d":{"openid":"u1"}}`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, signedWebhookRequest(t, secret, body))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook status = %d", rec.Code)
	}
	select {
	case meta := <-metas:
		if meta.ID != "EV-OK" || meta.Type != "FRIEND_ADD" || len(meta.Raw) == 0 {
			t.Fatalf("deduper meta = %+v", meta)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Deduper 未被调用")
	}
	select {
	case ev := <-c.Events():
		if ev.ID != "EV-OK" {
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("非重复事件未投递")
	}

	// 重复事件：只 ACK，不回调。
	dup := []byte(`{"id":"EV-DUP","op":0,"t":"FRIEND_ADD","d":{"openid":"u1"}}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, signedWebhookRequest(t, secret, dup))
	if rec.Code != http.StatusOK {
		t.Fatalf("dup webhook status = %d", rec.Code)
	}
	select {
	case meta := <-metas:
		if meta.ID != "EV-DUP" {
			t.Fatalf("deduper meta = %+v", meta)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Deduper 未收到重复事件")
	}
	select {
	case ev := <-c.Events():
		t.Fatalf("重复事件不应投递: %+v", ev)
	case <-time.After(150 * time.Millisecond):
	}

	cancel()
	<-runDone
	_ = c.Close()
}

// TestWebhookShutdownUnderBackpressure 满载反压下取消 Run 必须在有限时间内返回。
func TestWebhookShutdownUnderBackpressure(t *testing.T) {
	secret := "test-secret"
	c, err := NewWebhook(Config{AppID: "app", AppSecret: secret}, WebhookConfig{QueueSize: 512, Workers: 8})
	if err != nil {
		t.Fatalf("NewWebhook() error = %v", err)
	}
	h := c.WebhookHTTPHandler()

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() { runDone <- c.Run(ctx) }()

	// 灌入远超 eventBuffer 的事件且不消费 Events()，触发反压/丢弃路径。
	total := eventBuffer + 200
	for i := 0; i < total; i++ {
		body := []byte(fmt.Sprintf(`{"id":"EV-%d","op":0,"t":"FRIEND_ADD","d":{"openid":"u1"}}`, i))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, signedWebhookRequest(t, secret, body))
		if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("第 %d 条 webhook status = %d", i, rec.Code)
		}
	}

	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("满载关闭时 Run 未返回：疑似死锁")
	}

	// Close 也必须能返回（幂等）。
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("Close() 未返回")
	}
}

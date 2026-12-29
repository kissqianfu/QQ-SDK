package api

// retry_auth_test.go 锁定重试与鉴权失效策略：非幂等 POST 5xx 默认不重发、
// 429 不自动重试、401 / 40011027 后换新 token 重试一次。

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kissqianfu/QQ-SDK/core/event"
	"github.com/kissqianfu/QQ-SDK/core/send"
	"github.com/kissqianfu/QQ-SDK/core/token"
)

func TestPost5xxNotRetriedByDefault(t *testing.T) {
	var attempts int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		default:
			atomic.AddInt32(&attempts, 1)
			writeJSON(w, 500, `{"err_code":50015001,"message":"boom"}`)
		}
	})
	c := newClient(t, srv, token.NewMemory())

	_, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1))
	if err == nil {
		t.Fatal("Send() error = nil, want error")
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Fatalf("POST 5xx 被重发 %d 次，want 1（非幂等不重试）", got)
	}
}

func TestPost5xxRetriedWhenOptedIn(t *testing.T) {
	var attempts int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		default:
			n := atomic.AddInt32(&attempts, 1)
			if n < 3 {
				writeJSON(w, 503, `{"err_code":50015001,"message":"unavailable"}`)
				return
			}
			writeJSON(w, 200, `{"id":"m1","timestamp":"2026-07-21T10:30:00+08:00"}`)
		}
	})
	c, err := New(Config{
		AppID: "app", AppSecret: "secret",
		BaseURL:            srv.URL,
		TokenURL:           srv.URL + "/app/getAppAccessToken",
		Tokens:             token.NewMemory(),
		Sleep:              func(time.Duration) {},
		RetryNonIdempotent: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1)); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if got := atomic.LoadInt32(&attempts); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
}

// 401 换票与普通重试预算解耦：MaxAttempts=1 也必须保留「401 重取一次」。
func TestUnauthorizedRetriesEvenWithSingleAttempt(t *testing.T) {
	var msgCalls int32
	var tokenCalls int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			n := atomic.AddInt32(&tokenCalls, 1)
			tok := "t1"
			if n > 1 {
				tok = "t2"
			}
			writeJSON(w, 200, `{"access_token":"`+tok+`","expires_in":7200}`)
		default:
			atomic.AddInt32(&msgCalls, 1)
			if r.Header.Get("Authorization") != "QQBot t2" {
				writeJSON(w, 401, `{"err_code":11244,"message":"token invalid"}`)
				return
			}
			writeJSON(w, 200, `{"id":"m1"}`)
		}
	})
	c, err := New(Config{
		AppID: "app", AppSecret: "secret",
		BaseURL:  srv.URL,
		TokenURL: srv.URL + "/app/getAppAccessToken",
		Tokens:   token.NewMemory(),
		Sleep:    func(time.Duration) {},
		Retry:    &RetryConfig{MaxAttempts: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1)); err != nil {
		t.Fatalf("Send() error = %v（401 换票不应受 MaxAttempts 限制）", err)
	}
	if got := atomic.LoadInt32(&msgCalls); got != 2 {
		t.Fatalf("业务请求 %d 次, want 2", got)
	}
}

// 非幂等 POST 遇 429 默认不重发：平台没有"必然未处理"的契约，重发会造成重复消息。
func TestPost429NotRetriedByDefault(t *testing.T) {
	var attempts int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		default:
			atomic.AddInt32(&attempts, 1)
			writeJSON(w, 429, `{"err_code":40034100,"message":"rate limited"}`)
		}
	})
	c := newClient(t, srv, token.NewMemory())
	if _, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1)); err == nil {
		t.Fatal("429 应返回错误")
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Fatalf("attempts = %d, want 1（默认不重发）", got)
	}
}

// 官方 2026-12-18 重试策略：429 不在可重试列表，即使开了 RetryNonIdempotent 也不重发。
func TestPost429NotRetriedEvenWhenNonIdempotentEnabled(t *testing.T) {
	var attempts int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		default:
			atomic.AddInt32(&attempts, 1)
			writeJSON(w, 429, `{"err_code":40034100,"message":"rate limited"}`)
		}
	})
	c := newClientWithRetryNonIdem(t, srv)
	if _, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1)); err == nil {
		t.Fatal("Send() error = nil, want 429 error")
	}
	if got := atomic.LoadInt32(&attempts); got != 1 {
		t.Fatalf("attempts = %d, want 1（429 不自动重试）", got)
	}
}

func TestUnauthorizedRefreshesTokenOnce(t *testing.T) {
	var tokenCalls, msgCalls int32
	var lastAuth string
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			n := atomic.AddInt32(&tokenCalls, 1)
			tok := "t1"
			if n > 1 {
				tok = "t2"
			}
			writeJSON(w, 200, `{"access_token":"`+tok+`","expires_in":7200}`)
		default:
			atomic.AddInt32(&msgCalls, 1)
			lastAuth = r.Header.Get("Authorization")
			if lastAuth != "QQBot t2" {
				writeJSON(w, 401, `{"err_code":11244,"message":"token invalid"}`)
				return
			}
			writeJSON(w, 200, `{"id":"m1"}`)
		}
	})
	c := newClient(t, srv, token.NewMemory())
	if _, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1)); err != nil {
		t.Fatalf("Send() error = %v（401 后应换 token 重试一次）", err)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 2 {
		t.Fatalf("token 刷新 %d 次, want 2", got)
	}
	if got := atomic.LoadInt32(&msgCalls); got != 2 {
		t.Fatalf("业务请求 %d 次, want 2", got)
	}
	if lastAuth != "QQBot t2" {
		t.Fatalf("最后一次 Authorization = %q", lastAuth)
	}
}

func TestUnauthorizedWithoutDeleterReturnsError(t *testing.T) {
	var msgCalls int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		default:
			atomic.AddInt32(&msgCalls, 1)
			writeJSON(w, 401, `{"err_code":11244,"message":"token invalid"}`)
		}
	})
	// fakeStore 只实现 Store（不实现 Deleter）→ 不能失效缓存，直接返回 401 错误。
	c := newClient(t, srv, &fakeStore{tok: "tok"})
	_, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1))
	if err == nil {
		t.Fatal("Send() error = nil, want 401 error")
	}
	if got := atomic.LoadInt32(&msgCalls); got != 1 {
		t.Fatalf("msg calls = %d, want 1（无 Deleter 不重试）", got)
	}
}

// failDeleteStore 是 Delete 必失败的 TokenStore（模拟缓存删除失败）。
type failDeleteStore struct {
	*token.Memory
}

func (failDeleteStore) Delete(context.Context) error { return errors.New("delete boom") }

// Delete 失败时不得命中旧 token 重发请求：reauth 返回 false，按原 401 错误返回。
func TestReauthDeleteFailureDoesNotResend(t *testing.T) {
	var msgCalls, tokenCalls int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			atomic.AddInt32(&tokenCalls, 1)
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		default:
			atomic.AddInt32(&msgCalls, 1)
			writeJSON(w, 401, `{"err_code":11244,"message":"token invalid"}`)
		}
	})
	c := newClient(t, srv, &failDeleteStore{token.NewMemory()})
	_, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
		send.NewText("hi").ReplyTo("msg-1", 1))
	if err == nil {
		t.Fatal("Send() error = nil, want 401 error")
	}
	if got := atomic.LoadInt32(&msgCalls); got != 1 {
		t.Fatalf("业务请求 %d 次, want 1（Delete 失败不重发）", got)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Fatalf("token 刷新 %d 次, want 1（未重取 token）", got)
	}
}

// 40011027（AccessToken 无效/过期）：官方要求刷新凭证后重试一次，且不限 HTTP 状态码。
func TestTokenInvalidErrCodeRefreshesToken(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
	}{
		{"HTTP 400", http.StatusBadRequest},
		{"HTTP 200", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var tokenCalls, msgCalls int32
			srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/app/getAppAccessToken":
					n := atomic.AddInt32(&tokenCalls, 1)
					tok := "t1"
					if n > 1 {
						tok = "t2"
					}
					writeJSON(w, 200, `{"access_token":"`+tok+`","expires_in":7200}`)
				default:
					atomic.AddInt32(&msgCalls, 1)
					if r.Header.Get("Authorization") != "QQBot t2" {
						writeJSON(w, tc.status, `{"err_code":40011027,"message":"AccessToken无效或过期"}`)
						return
					}
					writeJSON(w, 200, `{"id":"m1"}`)
				}
			})
			c, err := New(Config{
				AppID: "app", AppSecret: "secret",
				BaseURL:  srv.URL,
				TokenURL: srv.URL + "/app/getAppAccessToken",
				Tokens:   token.NewMemory(),
				Sleep:    func(time.Duration) {},
				Retry:    &RetryConfig{MaxAttempts: 1}, // 换票重试不受普通重试预算限制
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.Send(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"},
				send.NewText("hi").ReplyTo("msg-1", 1)); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if got := atomic.LoadInt32(&tokenCalls); got != 2 {
				t.Fatalf("token 刷新 %d 次, want 2", got)
			}
			if got := atomic.LoadInt32(&msgCalls); got != 2 {
				t.Fatalf("业务请求 %d 次, want 2", got)
			}
		})
	}
}

// 2xx 响应体带非 0 err_code（服务端内部错误）也按错误处理并纳入重试。
func TestServerErrorIn200BodyRetried(t *testing.T) {
	var attempts int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		case "/users/@me":
			if atomic.AddInt32(&attempts, 1) == 1 {
				writeJSON(w, 200, `{"err_code":50015001,"message":"系统繁忙"}`)
				return
			}
			writeJSON(w, 200, `{"id":"bot","username":"b"}`)
		}
	})
	c := newClient(t, srv, token.NewMemory())
	if _, err := c.Me(context.Background()); err != nil {
		t.Fatalf("Me() error = %v", err)
	}
	if got := atomic.LoadInt32(&attempts); got != 2 {
		t.Fatalf("attempts = %d, want 2（2xx 内 err_code 服务端错误应重试）", got)
	}
}

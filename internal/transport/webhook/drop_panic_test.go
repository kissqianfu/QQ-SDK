package webhook

// drop_panic_test.go 覆盖 HTTP 请求路径的 OnDrop panic 恢复：
// 用户回调 panic 不得打崩请求处理，503（让平台重推）必须照常返回。

import (
	"context"
	"testing"
	"time"

	"github.com/kissqianfu/QQ-SDK/core/event"
)

func TestHTTPPathOnDropPanicRecovered(t *testing.T) {
	started := make(chan struct{}, 1)
	block := make(chan struct{})
	h, key, _ := newHandler(t, Options{
		QueueSize: 1,
		Workers:   1,
		OnEvent: func(_ context.Context, _ *event.Event) {
			started <- struct{}{}
			<-block
		},
		OnDrop: func(EventMeta) { panic("boom") },
	})

	post := func(id string) int {
		t.Helper()
		body := []byte(`{"id":"` + id + `","op":0,"t":"FRIEND_ADD","d":{"openid":"u1"}}`)
		req := signedRequest(t, key, body)
		rec := serve(h, body, map[string]string{
			SignatureHeader: req.Header.Get(SignatureHeader),
			TimestampHeader: req.Header.Get(TimestampHeader),
		})
		return rec.Code
	}

	if code := post("EV-1"); code != 200 {
		t.Fatalf("EV-1 status = %d", code)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker 未开始处理第一个事件")
	}
	if code := post("EV-2"); code != 200 { // 占满 QueueSize=1
		t.Fatalf("EV-2 status = %d", code)
	}
	// 队列满 → HTTP 路径调 OnDrop（会 panic）→ safeOnDrop 恢复 → 照常 503。
	if code := post("EV-3"); code != 503 {
		t.Fatalf("EV-3 status = %d, want 503（OnDrop panic 不应影响响应）", code)
	}
	if h.Dropped() < 1 {
		t.Fatalf("Dropped() = %d, want >=1", h.Dropped())
	}
	close(block)
}

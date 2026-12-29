package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kissqianfu/QQ-SDK/core/event"
	"github.com/kissqianfu/QQ-SDK/core/token"
)

// seededToken 预置有效 token：否则首次取 token 的请求也会打到 catch-all 测试服务器，
// 触发 input_mode 断言 panic → 5xx 无限重试 → 测试挂死到全局超时。
func seededToken(t *testing.T) token.Store {
	t.Helper()
	st := token.NewMemory()
	if err := st.Set(context.Background(), "tok-1", time.Hour); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	return st
}

func TestStartStreamRejectsGroup(t *testing.T) {
	c := newClient(t, testServer(t, func(w http.ResponseWriter, _ *http.Request) {}), seededToken(t))
	_, err := c.StartStream(context.Background(), Target{Scene: event.SceneGroup, ID: "g1"}, "hi", StreamConfig{MsgID: "m1"})
	if err == nil {
		t.Fatal("StartStream(group) error = nil, want 单聊限制错误")
	}
}

func TestStreamAnchorValidation(t *testing.T) {
	c := newClient(t, testServer(t, func(w http.ResponseWriter, _ *http.Request) {}), seededToken(t))
	_, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "",
		StreamConfig{MsgID: "m1", EventID: "e1"})
	if err == nil {
		t.Fatal("StartStream(msg_id+event_id) error = nil, want 二选一错误")
	}
}

// 发帧期间不得持有状态锁：慢请求不能把 ID() 一起堵住
// （旧实现整段 HTTP 都在 s.mu 里，ID()/Done() 要等到请求返回）。
func TestStreamFrameReleasesLockDuringRequest(t *testing.T) {
	var block atomic.Bool
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var frames int32

	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/users/u1/stream_messages" {
			http.NotFound(w, r)
			return
		}
		if atomic.AddInt32(&frames, 1) > 1 && block.Load() {
			enterOnce(entered)
			<-release
		}
		writeJSON(w, 200, `{"id":"stream-1","timestamp":"2026-07-21T10:00:00+08:00","remain_msg_len":100}`)
	})
	c := newClient(t, srv, seededToken(t))
	st, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "a", StreamConfig{})
	if err != nil {
		t.Fatalf("StartStream() error = %v", err)
	}

	block.Store(true)
	sendDone := make(chan struct{})
	go func() {
		defer close(sendDone)
		_, _ = st.AppendDelta(context.Background(), "b")
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("第二帧请求未到达服务端")
	}
	idDone := make(chan string, 1)
	go func() { idDone <- st.ID() }()
	select {
	case got := <-idDone:
		if got != "stream-1" {
			t.Fatalf("ID = %q, want stream-1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("发帧请求期间 ID() 被阻塞：状态锁被网络 IO 持有")
	}
	close(release)
	<-sendDone
}

// enterOnce 非阻塞地通知一次（重复调用不阻塞）。
func enterOnce(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func TestStreamLifecycle(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []map[string]any
	)
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/users/u1/stream_messages" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		bodies = append(bodies, body)
		n := len(bodies)
		mu.Unlock()
		switch n {
		case 1:
			writeJSON(w, 200, `{"id":"stream-1","timestamp":"2026-07-21T10:00:00+08:00","ext_info":{"ref_idx":"REFIDX_X=="},"remain_msg_len":100}`)
		case 2:
			writeJSON(w, 200, `{"id":"stream-1","timestamp":"2026-07-21T10:00:01+08:00","remain_msg_len":50}`)
		case 3:
			writeJSON(w, 200, `{"id":"stream-1","timestamp":"2026-07-21T10:00:02+08:00","remain_msg_len":0}`)
		}
	})
	c := newClient(t, srv, seededToken(t))

	st, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "正在生成",
		StreamConfig{MsgID: "MSG-1", ContentType: StreamMarkdown})
	if err != nil {
		t.Fatalf("StartStream() error = %v", err)
	}
	if st.ID() != "stream-1" {
		t.Fatalf("ID = %q, want stream-1", st.ID())
	}

	if _, err := st.AppendDelta(context.Background(), "第一段"); err != nil {
		t.Fatalf("AppendDelta() error = %v", err)
	}
	fin, err := st.Finish(context.Background())
	if err != nil {
		t.Fatalf("Finish() error = %v", err)
	}
	if fin.ID != "stream-1" || fin.Timestamp.IsZero() {
		t.Fatalf("finish frame = %+v", fin)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 3 {
		t.Fatalf("bodies = %d 帧", len(bodies))
	}
	// 首片：index=0、state=1、msg_id、默认 seq=1、content_type 透传。
	b0 := bodies[0]
	if b0["index"].(float64) != 0 || b0["input_state"].(float64) != 1 ||
		b0["msg_id"] != "MSG-1" || b0["msg_seq"].(float64) != 1 ||
		b0["content_type"] != StreamMarkdown || b0["content_raw"] != "正在生成" {
		t.Fatalf("首片 body = %+v", b0)
	}
	if _, has := b0["stream_msg_id"]; has {
		t.Fatal("首片不应携带 stream_msg_id")
	}
	// 续片：携带 stream_msg_id、index=1、append 模式。
	b1 := bodies[1]
	if b1["stream_msg_id"] != "stream-1" || b1["index"].(float64) != 1 ||
		b1["input_mode"] != "append" || b1["content_raw"] != "第一段" {
		t.Fatalf("续片 body = %+v", b1)
	}
	// 结束片：input_state=10，无 content_raw。
	b2 := bodies[2]
	if b2["input_state"].(float64) != 10 || b2["index"].(float64) != 2 {
		t.Fatalf("结束片 body = %+v", b2)
	}
	if _, has := b2["content_raw"]; has {
		t.Fatal("结束片不应有 content_raw")
	}

	// 结束后再追加必须报错。
	if _, err := st.AppendDelta(context.Background(), "late"); err == nil {
		t.Fatal("结束后 AppendDelta error = nil, want error")
	}
}

func TestStreamReplacePrefixCheck(t *testing.T) {
	var mu sync.Mutex
	var streamModes []string
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		streamModes = append(streamModes, body["input_mode"].(string))
		mu.Unlock()
		writeJSON(w, 200, `{"id":"stream-2","timestamp":"2026-07-21T10:00:00+08:00"}`)
	})
	c := newClient(t, srv, seededToken(t))

	st, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "abc",
		StreamConfig{EventID: "EV-1"})
	if err != nil {
		t.Fatalf("StartStream() error = %v", err)
	}
	// 前缀被改：本地拦截，不发请求。
	if _, err := st.ReplaceFull(context.Background(), "xyz"); err == nil {
		t.Fatal("ReplaceFull(prefix broken) error = nil, want 本地 40007 拦截")
	}
	// 合法前缀扩展：replace 通过，且已下发前缀随之更新。
	if _, err := st.ReplaceFull(context.Background(), "abcdef"); err != nil {
		t.Fatalf("ReplaceFull(extend) error = %v", err)
	}
	// event_id 锚点在请求体里（连续 replace 同前缀也放行）。
	if _, err := st.ReplaceFull(context.Background(), "abcdefg"); err != nil {
		t.Fatalf("ReplaceFull(same) error = %v", err)
	}
	mu.Lock()
	modes := append([]string(nil), streamModes...)
	mu.Unlock()
	if modes[0] != "append" || modes[1] != "replace" || modes[2] != "replace" {
		t.Fatalf("modes = %v", modes)
	}
}

func TestStreamFrameTimestampRFC3339(t *testing.T) {
	srv := testServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, `{"id":"s","timestamp":"2026-07-21T10:00:00+08:00","remain_msg_len":9}`)
	})
	c := newClient(t, srv, seededToken(t))
	st, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "x",
		StreamConfig{MsgID: "m"})
	if err != nil {
		t.Fatalf("StartStream() error = %v", err)
	}
	// 首帧结果在 StartStream 内部消化；用 AppendDelta 验证 remain/timestamp 解析。
	frame, err := st.AppendDelta(context.Background(), "y")
	if err != nil {
		t.Fatalf("AppendDelta() error = %v", err)
	}
	want := time.Date(2026, 7, 21, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	if !frame.Timestamp.Equal(want) {
		t.Fatalf("Timestamp = %v, want %v", frame.Timestamp, want)
	}
	if frame.RemainMsgLen != 9 {
		t.Fatalf("RemainMsgLen = %d, want 9", frame.RemainMsgLen)
	}
}

// 流式首帧的 content_type 不能原样下发空值：平台要求显式给 text/markdown。
func TestStartStreamDefaultsContentType(t *testing.T) {
	var gotBody map[string]any
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeJSON(w, 200, `{"access_token":"tok","expires_in":7200}`)
		case "/v2/users/u1/stream_messages":
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			writeJSON(w, 200, `{"id":"stream-1","timestamp":"2026-07-21T10:30:00+08:00"}`)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	c := newClient(t, srv, token.NewMemory())

	if _, err := c.StartStream(context.Background(),
		Target{Scene: event.SceneC2C, ID: "u1"}, "正在生成", StreamConfig{MsgID: "msg-1"}); err != nil {
		t.Fatalf("StartStream() error = %v", err)
	}
	if gotBody["content_type"] != StreamText {
		t.Fatalf("content_type = %v, want %q（空值必须归一化，不能原样下发）",
			gotBody["content_type"], StreamText)
	}
}

// TestStreamSuggestPromptLifecycle 覆盖 2026-12-18 流式自动建议：
// 状态 11（生成中占位）+ 状态 20（完成并携带 suggest_prompt），带建议时不再发状态 10。
func TestStreamSuggestPromptLifecycle(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []map[string]any
	)
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/users/u1/stream_messages" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		writeJSON(w, 200, `{"id":"stream-1","timestamp":"2026-07-21T10:00:00+08:00"}`)
	})
	c := newClient(t, srv, seededToken(t))
	st, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "正文",
		StreamConfig{MsgID: "m1", ContentType: StreamMarkdown, SuggestPrompts: []string{"继续展开讲讲", "换个说法"}})
	if err != nil {
		t.Fatalf("StartStream() error = %v", err)
	}
	if _, err := st.SuggestGenerating(context.Background()); err != nil {
		t.Fatalf("SuggestGenerating() error = %v", err)
	}
	if _, err := st.Finish(context.Background()); err != nil {
		t.Fatalf("Finish() error = %v", err)
	}
	// 状态 20 结束后句柄不可再用。
	if _, err := st.AppendDelta(context.Background(), "late"); err == nil {
		t.Fatal("状态 20 结束后 AppendDelta 应报错")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 3 {
		t.Fatalf("frames = %d, want 3", len(bodies))
	}
	if bodies[0]["input_state"].(float64) != 1 {
		t.Fatalf("首帧 state = %v, want 1", bodies[0]["input_state"])
	}
	if bodies[1]["input_state"].(float64) != 11 {
		t.Fatalf("建议生成中帧 state = %v, want 11", bodies[1]["input_state"])
	}
	last := bodies[2]
	if last["input_state"].(float64) != 20 {
		t.Fatalf("结束帧 state = %v, want 20（带建议不能发状态 10）", last["input_state"])
	}
	if _, has := last["content_raw"]; has {
		t.Fatalf("状态 20 占位帧不应带 content_raw: %+v", last)
	}
	prompts, ok := last["suggest_prompt"].([]any)
	if !ok || len(prompts) != 2 {
		t.Fatalf("suggest_prompt = %#v", last["suggest_prompt"])
	}
	first, _ := prompts[0].(map[string]any)
	if first["text"] != "继续展开讲讲" {
		t.Fatalf("suggest_prompt[0] = %#v", prompts[0])
	}
}

// TestStreamFinishWithSuggest 覆盖完成时动态传入自动建议（本地校验失败不发帧）。
func TestStreamFinishWithSuggest(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []map[string]any
	)
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/users/u1/stream_messages" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		writeJSON(w, 200, `{"id":"stream-1","timestamp":"2026-07-21T10:00:00+08:00"}`)
	})
	c := newClient(t, srv, seededToken(t))
	st, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "正文",
		StreamConfig{MsgID: "m1"})
	if err != nil {
		t.Fatalf("StartStream() error = %v", err)
	}
	if _, err := st.FinishWithSuggest(context.Background()); err == nil {
		t.Fatal("FinishWithSuggest(空) 应报错")
	}
	if _, err := st.FinishWithSuggest(context.Background(), "a", "b", "c", "d"); err == nil {
		t.Fatal("FinishWithSuggest(4 条) 应被本地拒绝")
	}
	mu.Lock()
	n := len(bodies)
	mu.Unlock()
	if n != 1 {
		t.Fatalf("非法建议不应发帧，frames = %d, want 1", n)
	}
	if _, err := st.FinishWithSuggest(context.Background(), "继续展开讲讲"); err != nil {
		t.Fatalf("FinishWithSuggest() error = %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 {
		t.Fatalf("frames = %d, want 2", len(bodies))
	}
	last := bodies[1]
	if last["input_state"].(float64) != 20 {
		t.Fatalf("state = %v, want 20", last["input_state"])
	}
	prompts, ok := last["suggest_prompt"].([]any)
	if !ok || len(prompts) != 1 {
		t.Fatalf("suggest_prompt = %#v", last["suggest_prompt"])
	}
}

// TestStartStreamRejectsInvalidSuggestPrompts 覆盖开流前校验自动建议，非法时不触达平台。
func TestStartStreamRejectsInvalidSuggestPrompts(t *testing.T) {
	var calls int32
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		writeJSON(w, 200, `{"id":"stream-1"}`)
	})
	c := newClient(t, srv, seededToken(t))
	if _, err := c.StartStream(context.Background(), Target{Scene: event.SceneC2C, ID: "u1"}, "x",
		StreamConfig{MsgID: "m1", SuggestPrompts: []string{"a", "b", "c", "d"}}); err == nil {
		t.Fatal("StartStream(4 条建议) 应报错")
	}
	if got := atomic.LoadInt32(&calls); got != 0 {
		t.Fatalf("非法建议仍发出 %d 次请求", got)
	}
}

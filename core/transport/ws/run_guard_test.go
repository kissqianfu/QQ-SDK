package ws

// run_guard_test.go 覆盖 Run 的入口护栏：emit 为 nil 报错、并发 Run 直接拒绝。

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kissqianfu/QQ-SDK/core/event"
)

// unreachableGatewayURL 是必然连接失败的地址（端口 1 无监听，拨号立即失败），
// 让 Run 阻塞在重连循环里而不真正建连。
const unreachableGatewayURL = "ws://127.0.0.1:1/nope"

func noopEmit(*event.Event) error { return nil }

// TestRunNilEmit：emit 为 nil 必须立即报错，且失败后不占住并发护栏。
func TestRunNilEmit(t *testing.T) {
	tr, err := New(Options{
		AppID:      "app-1",
		Token:      func(context.Context) (string, error) { return "tok", nil },
		GatewayURL: unreachableGatewayURL,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := tr.Run(context.Background(), nil); err == nil {
		t.Fatal("Run(nil emit) error = nil, want 报错")
	}

	// 护栏必须已释放：再次 Run 应能占住（卡在不可达地址的重连循环里）。
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- tr.Run(ctx, noopEmit) }()
	defer cancel()
	time.Sleep(100 * time.Millisecond)
	if err := tr.Run(context.Background(), noopEmit); err == nil || !strings.Contains(err.Error(), "Run 已在运行") {
		t.Fatalf("nil-emit 失败后并发 Run error = %v, want Run 已在运行（护栏应已被第一次 Run 占住）", err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run 未随 cancel 退出")
	}
}

// TestRunRejectsConcurrent：第二个 Run 必须立即被拒绝，第一个 Run 不受影响。
func TestRunRejectsConcurrent(t *testing.T) {
	tr, err := New(Options{
		AppID:      "app-1",
		Token:      func(context.Context) (string, error) { return "tok", nil },
		GatewayURL: unreachableGatewayURL,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- tr.Run(ctx, noopEmit) }()
	defer cancel()
	time.Sleep(100 * time.Millisecond)

	if err := tr.Run(context.Background(), noopEmit); err == nil || !strings.Contains(err.Error(), "Run 已在运行") {
		t.Fatalf("并发 Run error = %v, want 拒绝", err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("第一个 Run() error = %v, want nil after cancel", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("第一个 Run 未随 cancel 退出")
	}

	// Run 退出后护栏必须复位：再次 Run 应能占住护栏（第三个 Run 被拒绝即为占住）。
	ctx2, cancel2 := context.WithCancel(context.Background())
	done2 := make(chan error, 1)
	go func() { done2 <- tr.Run(ctx2, noopEmit) }()
	defer cancel2()
	time.Sleep(100 * time.Millisecond)
	if err := tr.Run(context.Background(), noopEmit); err == nil || !strings.Contains(err.Error(), "Run 已在运行") {
		t.Fatalf("Run 退出后再 Run 未复位护栏：error = %v, want Run 已在运行", err)
	}
	cancel2()
	<-done2
}

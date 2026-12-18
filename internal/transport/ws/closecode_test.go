package ws

// closecode_test.go 锁定关闭码三分类（依据官方 WebSocket 错误码表）：
// terminal=停止重连；resumeForbidden=清 session 后 Identify；reconnect=退避重连。

import (
	"errors"
	"testing"

	"github.com/gorilla/websocket"
)

func TestClassifyClose(t *testing.T) {
	cases := []struct {
		code int
		want closeAction
	}{
		{4001, closeTerminal},        // 无效 opcode
		{4002, closeTerminal},        // 无效 payload
		{4003, closeTerminal},        // 未鉴权
		{4004, closeTerminal},        // 鉴权失败（AppID/Secret 配错）
		{4010, closeTerminal},        // 无效 shard
		{4011, closeTerminal},        // 需要分片
		{4012, closeTerminal},        // 无效 version
		{4013, closeTerminal},        // 无效 intent
		{4014, closeTerminal},        // intent 无权限
		{4914, closeTerminal},        // 机器人已下架
		{4915, closeTerminal},        // 机器人已封禁
		{4006, closeResumeForbidden}, // 无效 session id
		{4007, closeResumeForbidden}, // seq 错误
		{4900, closeResumeForbidden}, // 内部错误
		{4913, closeResumeForbidden},
		{4008, closeReconnect}, // 发送过快
		{4009, closeReconnect}, // 连接过期
		{1000, closeReconnect}, // 正常关闭
		{1001, closeReconnect}, // going away
		{1006, closeReconnect}, // 异常关闭（传输层）
		{0, closeReconnect},    // 未知
	}
	for _, tc := range cases {
		if got := classifyClose(tc.code); got != tc.want {
			t.Errorf("classifyClose(%d) = %v, want %v", tc.code, got, tc.want)
		}
	}
}

func TestReadErrorWrapsCloseCode(t *testing.T) {
	err := readError(&websocket.CloseError{Code: 4014, Text: "intent not allowed"})
	var ce *wsCloseError
	if !errors.As(err, &ce) {
		t.Fatalf("readError() = %T %v, want *wsCloseError", err, err)
	}
	if ce.code != 4014 || ce.text != "intent not allowed" {
		t.Fatalf("close error = %+v", ce)
	}
}
